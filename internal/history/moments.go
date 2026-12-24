package history

import (
	"bytes"
	"compress/flate"
	"encoding/json"
	"io"
	"math"
	"strconv"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	// digits is how exactly large and broken numbers are kept.
	digits = 4
	// large is where whole numbers start to be shortened. Smaller ones can be
	// names, such as the port of a web page.
	large = 1e6

	// mostMoments limits how much one request can ask for.
	mostMoments = 60
)

// exact are fields whose numbers keep all digits.
var exact = map[string]bool{"time": true, "since": true, "until": true, "id": true}

// saveMoment compresses a sample. Moments that follow each other are almost
// the same, so all of an hour use its first one as a dictionary.
func (r *Recorder) saveMoment(at int64, sample monitor.Sample) error {
	text, err := shorten(sample)
	if err != nil {
		return err
	}
	moment := store.Moment{Time: at, Base: r.base.Time, Rank: everyMinute}
	switch {
	case r.base.Time == 0 || at/hour != r.base.Time/hour:
		moment.Base, moment.Rank = at, everyHour
	case at/middle != (at-minute)/middle:
		moment.Rank = everyTenMinutes
	}
	dictionary := r.baseText
	if moment.Base == at {
		dictionary = nil
	}
	if moment.Content, err = compress(text, dictionary); err != nil {
		return err
	}
	if err := r.store.SaveMoment(moment); err != nil {
		return err
	}
	if moment.Base == at {
		r.base, r.baseText = moment, text
	}
	return nil
}

// Moments returns the state of the rack at the end of several periods that
// follow each other, as JSON. Periods without a recording are null.
func (r *Recorder) Moments(from, period int64, count int) ([]json.RawMessage, error) {
	if from < 0 || period < minute || count < 1 || count > mostMoments {
		return nil, ErrUnknownRange
	}
	found, err := r.store.Moments(from, period, count)
	if err != nil {
		return nil, err
	}
	bases := map[int64][]byte{}
	list := make([]json.RawMessage, count)
	for number := range list {
		moment, known := found[number]
		if !known {
			list[number] = json.RawMessage("null")
			continue
		}
		base := bases[moment.Base]
		if base == nil {
			if base, err = extract(moment.BaseContent, nil); err != nil {
				return nil, err
			}
			bases[moment.Base] = base
		}
		list[number] = base
		if moment.Base != moment.Time {
			if list[number], err = extract(moment.Content, base); err != nil {
				return nil, err
			}
		}
	}
	return list, nil
}

func compress(text, dictionary []byte) ([]byte, error) {
	var compressed bytes.Buffer
	writer, err := flate.NewWriterDict(&compressed, flate.BestCompression, dictionary)
	if err != nil {
		return nil, err
	}
	if _, err := writer.Write(text); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return compressed.Bytes(), nil
}

func extract(content, dictionary []byte) ([]byte, error) {
	reader := flate.NewReaderDict(bytes.NewReader(content), dictionary)
	defer reader.Close()
	return io.ReadAll(reader)
}

// shorten writes a sample as JSON without digits that nobody would see.
func shorten(sample monitor.Sample) ([]byte, error) {
	text, err := json.Marshal(sample)
	if err != nil {
		return nil, err
	}
	var content any
	if err := json.Unmarshal(text, &content); err != nil {
		return nil, err
	}
	return json.Marshal(round(content, ""))
}

func round(value any, field string) any {
	switch value := value.(type) {
	case map[string]any:
		for name, entry := range value {
			value[name] = round(entry, name)
		}
	case []any:
		for index, entry := range value {
			value[index] = round(entry, field)
		}
	case float64:
		if whole := value == math.Trunc(value); !exact[field] && (!whole || math.Abs(value) >= large) {
			return json.Number(strconv.FormatFloat(value, 'g', digits, 64))
		}
	}
	return value
}
