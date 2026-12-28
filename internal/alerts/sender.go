package alerts

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	targetsSetting   = "alert-targets"
	heartbeatSetting = "alert-heartbeat"

	mostTargets    = 10
	longestName    = 40
	longestField   = 2000
	sendTimeout    = 15 * time.Second
	mostWaiting    = 50
	heartbeatEvery = time.Minute
	largestAnswer  = 1 << 20
	// tooOld is when a message that never got through is given up.
	tooOld = 24 * time.Hour
)

// retries are the pauses after a message did not get through. The last one repeats.
var retries = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}

var (
	ErrUnknownTarget = errors.New("there is no such place for messages")
	ErrTooMany       = fmt.Errorf("up to %d places for messages are possible", mostTargets)
	errLong          = errors.New("this is too long")
)

// TargetInfo describes a target without its secrets.
type TargetInfo struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Place is the server or the email address that messages go to.
	Place   string `json:"place"`
	Serious bool   `json:"serious"`
	// SentAt is when the last message got through since the start, or nil.
	SentAt *int64 `json:"sentAt"`
	// Problem explains why the last message did not get through, or is empty.
	Problem string `json:"problem"`
}

// Heartbeat tells another service every minute that everything works, so that
// this service can raise the alarm when it stops.
type Heartbeat struct {
	// Place is the server that is called, or empty while it is off.
	Place   string `json:"place"`
	SentAt  *int64 `json:"sentAt"`
	Problem string `json:"problem"`
}

// Sender brings messages to the owner.
type Sender struct {
	store  *store.Store
	log    *slog.Logger
	client *http.Client
	// roots sign the certificates of mail servers. Those of the system are used when it is nil.
	roots *x509.CertPool
	wake  chan struct{}
	stop  context.CancelFunc
	done  sync.WaitGroup

	mu        sync.Mutex
	targets   []Target
	states    map[string]*state
	heartbeat string
	beat      state
}

// state is how sending to a target went.
type state struct {
	waiting []delivery
	sentAt  *int64
	problem string
	busy    bool
}

type delivery struct {
	message Message
	tries   int
	due     time.Time
}

func NewSender(database *store.Store, log *slog.Logger) (*Sender, error) {
	sender := &Sender{
		store: database, log: log, wake: make(chan struct{}, 1), states: map[string]*state{},
		client: &http.Client{
			Timeout: sendTimeout,
			// Another address could be anywhere, and the secrets would go there too.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	if _, err := database.Setting(targetsSetting, &sender.targets); err != nil {
		return nil, err
	}
	if _, err := database.Setting(heartbeatSetting, &sender.heartbeat); err != nil {
		return nil, err
	}
	return sender, nil
}

// Start sends messages until Close. Alive returns an error while the app does
// not work as it should.
func (s *Sender) Start(alive func() error) {
	ctx, stop := context.WithCancel(context.Background())
	s.stop = stop
	s.done.Go(func() { s.deliver(ctx) })
	s.done.Go(func() { s.keepBeating(ctx, alive) })
}

func (s *Sender) Close() {
	s.stop()
	s.done.Wait()
}

// Send queues a message for all targets.
func (s *Sender) Send(message Message, options Options) {
	message.zone, message.link = options.Quiet.zone(), options.Link
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, target := range s.targets {
		kept := message.only(target.Serious)
		if kept.empty() {
			continue
		}
		current := s.stateOf(target.ID)
		if len(current.waiting) == mostWaiting {
			// The first one may be on its way.
			current.waiting = slices.Delete(current.waiting, 1, 2)
		}
		current.waiting = append(current.waiting, delivery{message: kept})
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// stateOf needs the lock to be held.
func (s *Sender) stateOf(id string) *state {
	if s.states[id] == nil {
		s.states[id] = &state{}
	}
	return s.states[id]
}

// deliver sends what is queued, for each target one message after the other.
func (s *Sender) deliver(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	var sending sync.WaitGroup
	defer sending.Wait()
	for {
		s.mu.Lock()
		for _, target := range s.targets {
			current := s.stateOf(target.ID)
			if current.busy || len(current.waiting) == 0 || time.Now().Before(current.waiting[0].due) {
				continue
			}
			current.busy = true
			next := current.waiting[0]
			sending.Go(func() {
				err := s.post(ctx, target, next.message)
				if ctx.Err() == nil {
					s.finish(target, next, err)
				}
			})
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-ticker.C:
		}
	}
}

// finish notes how a delivery went.
func (s *Sender) finish(target Target, sent delivery, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.stateOf(target.ID)
	current.busy = false
	if len(current.waiting) == 0 {
		return
	}
	if err == nil {
		current.waiting, current.sentAt, current.problem = current.waiting[1:], new(time.Now().Unix()), ""
		select {
		case s.wake <- struct{}{}:
		default:
		}
		return
	}
	if current.problem != err.Error() {
		s.log.Warn("an alert did not get through", "to", target.Kind, "error", err)
	}
	current.problem = err.Error()
	if time.Since(sent.message.At) > tooOld {
		current.waiting = current.waiting[1:]
		return
	}
	sent.due = time.Now().Add(retries[min(sent.tries, len(retries)-1)])
	sent.tries++
	current.waiting[0] = sent
}

// post sends one message.
func (s *Sender) post(ctx context.Context, target Target, message Message) error {
	service, known := services[target.Kind]
	if !known {
		return ErrUnknownTarget
	}
	if service.send != nil {
		return service.send(ctx, s, target, message)
	}
	address, content := service.request(target, message)
	body, err := json.Marshal(content)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(body))
	if err != nil {
		return errAddress
	}
	request.Header.Set("Content-Type", "application/json")
	if service.sign != nil {
		service.sign(target, request.Header, body, time.Now())
	}
	_, err = s.answer(request, service)
	return err
}

// answer sends a request. Its errors never contain the address, which can be a secret.
func (s *Sender) answer(request *http.Request, service service) ([]byte, error) {
	request.Header.Set("User-Agent", "MagiRack")
	response, err := s.client.Do(request)
	if err != nil {
		var problem *url.Error
		if errors.As(err, &problem) {
			err = problem.Err
		}
		s.log.Debug("sending a message", "error", err)
		if strings.Contains(err.Error(), "certificate") {
			return nil, fmt.Errorf("the certificate of %s is not trusted", request.URL.Host)
		}
		return nil, fmt.Errorf("there is no answer from %s", request.URL.Host)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, largestAnswer))
	switch {
	case response.StatusCode < 300 && err == nil:
		return content, nil
	case service.refusals[response.StatusCode] != "":
		return nil, errors.New(service.refusals[response.StatusCode])
	case response.StatusCode < 400:
		return nil, errors.New("the address leads to another one. Use the final address")
	case response.StatusCode == http.StatusNotFound:
		return nil, errors.New("there is nothing at this address")
	default:
		return nil, fmt.Errorf("%s answers with error %d", service.name, response.StatusCode)
	}
}

// Targets lists where messages go.
func (s *Sender) Targets() []TargetInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := make([]TargetInfo, len(s.targets))
	for index, target := range s.targets {
		current := s.stateOf(target.ID)
		goal := place(target.Address)
		if service := services[target.Kind]; service.place != nil {
			goal = service.place(target)
		}
		list[index] = TargetInfo{
			ID: target.ID, Kind: target.Kind, Name: target.Name, Place: goal, Serious: target.Serious,
			SentAt: current.sentAt, Problem: current.problem,
		}
	}
	return list
}

func place(address string) string {
	parsed, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return parsed.Host
}

// Add sends a test message and saves the target when it got through.
func (s *Sender) Add(ctx context.Context, target Target, options Options) error {
	service, known := services[target.Kind]
	if !known {
		return ErrUnknownTarget
	}
	for _, field := range []*string{&target.Name, &target.Address, &target.Secret, &target.Chat, &target.User, &target.From, &target.To} {
		*field = strings.TrimSpace(*field)
		if len(*field) > longestField {
			return errLong
		}
	}
	if utf8.RuneCountInString(target.Name) > longestName {
		return errLong
	}
	s.mu.Lock()
	count := len(s.targets)
	s.mu.Unlock()
	if count >= mostTargets {
		return ErrTooMany
	}
	if err := service.check(ctx, s, &target); err != nil {
		return err
	}
	if err := s.post(ctx, target, test(options)); err != nil {
		return err
	}
	target.ID = rand.Text()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stateOf(target.ID).sentAt = new(time.Now().Unix())
	return s.save(append(slices.Clone(s.targets), target))
}

func test(options Options) Message {
	return Message{Event: EventTest, At: time.Now(), zone: options.Quiet.zone(), link: options.Link}
}

// save needs the lock to be held.
func (s *Sender) save(targets []Target) error {
	if err := s.store.SaveSetting(targetsSetting, targets); err != nil {
		return err
	}
	s.targets = targets
	return nil
}

// Test sends a test message to a saved target.
func (s *Sender) Test(ctx context.Context, id string, options Options) error {
	s.mu.Lock()
	index := s.find(id)
	if index < 0 {
		s.mu.Unlock()
		return ErrUnknownTarget
	}
	target := s.targets[index]
	s.mu.Unlock()
	err := s.post(ctx, target, test(options))
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.stateOf(id)
	if err != nil {
		current.problem = err.Error()
		return err
	}
	current.sentAt, current.problem = new(time.Now().Unix()), ""
	return nil
}

// find needs the lock to be held.
func (s *Sender) find(id string) int {
	return slices.IndexFunc(s.targets, func(target Target) bool { return target.ID == id })
}

// Change tells whether a target gets only serious alerts.
func (s *Sender) Change(id string, serious bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.find(id)
	if index < 0 {
		return ErrUnknownTarget
	}
	targets := slices.Clone(s.targets)
	targets[index].Serious = serious
	return s.save(targets)
}

func (s *Sender) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.find(id)
	if index < 0 {
		return ErrUnknownTarget
	}
	delete(s.states, id)
	return s.save(slices.Delete(slices.Clone(s.targets), index, index+1))
}

// Heartbeat returns how the calls to the other service go.
func (s *Sender) Heartbeat() Heartbeat {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Heartbeat{Place: place(s.heartbeat), SentAt: s.beat.sentAt, Problem: s.beat.problem}
}

// SetHeartbeat calls the address once and saves it when that worked. An empty one turns it off.
func (s *Sender) SetHeartbeat(ctx context.Context, address string) error {
	address = strings.TrimSpace(address)
	if address != "" {
		if _, err := parse(address); err != nil {
			return err
		}
		if err := s.call(ctx, address); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.store.SaveSetting(heartbeatSetting, address); err != nil {
		return err
	}
	s.heartbeat, s.beat = address, state{}
	if address != "" {
		s.beat.sentAt = new(time.Now().Unix())
	}
	return nil
}

func (s *Sender) call(ctx context.Context, address string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return errAddress
	}
	_, err = s.answer(request, service{name: request.URL.Host})
	return err
}

func (s *Sender) keepBeating(ctx context.Context, alive func() error) {
	ticker := time.NewTicker(heartbeatEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		s.mu.Lock()
		address := s.heartbeat
		s.mu.Unlock()
		if address == "" {
			continue
		}
		err := alive()
		if err == nil {
			err = s.call(ctx, address)
		}
		s.mu.Lock()
		if s.heartbeat == address && ctx.Err() == nil {
			if err == nil {
				s.beat = state{sentAt: new(time.Now().Unix())}
			} else {
				s.beat.problem = err.Error()
			}
		}
		s.mu.Unlock()
	}
}
