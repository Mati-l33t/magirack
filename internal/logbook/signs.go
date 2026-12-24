package logbook

import (
	"regexp"

	"github.com/Mati-l33t/magirack/internal/store"
)

// Sign is something in the log that is known to freeze servers.
type Sign struct {
	Title string `json:"title"`
	// Hint tells what to look at.
	Hint string `json:"hint"`
	// Count is how many lines say so, and Line is the last one.
	Count int           `json:"count"`
	Line  store.LogLine `json:"line"`
}

var known = []struct {
	pattern     *regexp.Regexp
	title, hint string
}{
	{
		regexp.MustCompile(`(?i)out of memory|oom-kill|invoked oom-killer|page allocation failure`),
		"The memory was full", "Find out which container or VM needs so much, and give it a limit.",
	},
	{
		regexp.MustCompile(`(?i)machine check|hardware error|\bmce: |uncorrect(ed|able) (memory )?error|edac .*\bue\b`),
		"The hardware reported an error", "This is often the memory, the processor or the power supply. A memory test over night is a good start.",
	},
	{
		regexp.MustCompile(`(?i)thermal.*(critical|shutdown|throttl)|temperature above threshold|critical temperature`),
		"The processor was too hot", "Look at the fans, the dust and the heat sink.",
	},
	{
		regexp.MustCompile(`(?i)soft lockup|hard lockup|rcu.*(stall|self-detected)|watchdog: bug|nmi watchdog`),
		"The processor was stuck", "Often a driver, a virtual machine or an unstable BIOS setting. Look for updates of the BIOS and the kernel.",
	},
	{
		regexp.MustCompile(`(?i)kernel panic|\boops\b|bug: (unable|kernel)|general protection fault|call trace`),
		"The kernel crashed", "The lines around it name the driver. An update or another kernel version can help.",
	},
	{
		regexp.MustCompile(`(?i)\bata\d+(\.\d+)?: .*(exception|failed command|hard resetting|link is slow|comreset|frozen)|nvme.*(timeout|controller is down|resetting)|i/o error|critical medium error|blk_update_request|usb.*(reset|disconnect).*storage`),
		"A disk did not answer", "Look at its cable, its power and its health on the Storage page.",
	},
	{
		regexp.MustCompile(`(?i)blocked for more than \d+ seconds|hung_task`),
		"Programs waited for a disk or the network", "Often a slow or broken disk, or a network share that is gone.",
	},
	{
		regexp.MustCompile(`(?i)no space left on device|filesystem.*full`),
		"A disk was full", "Look at the system disk first.",
	},
	{
		regexp.MustCompile(`(?i)(ext4|xfs|btrfs)[- (].*(error|corrupt)|remounting filesystem read-only|remount-ro`),
		"A file system has errors", "Check it, and look at the health of its disk.",
	},
	{
		regexp.MustCompile(`(?i)netdev watchdog|transmit queue .* timed out|detected hardware unit hang`),
		"The network card was stuck", "The server may still have been running. Look for a driver update or try another card.",
	},
}

// findSigns looks for reasons in the lines from before a stop.
func findSigns(lines []store.LogLine) []Sign {
	signs := []Sign{}
	for _, entry := range known {
		sign := Sign{Title: entry.title, Hint: entry.hint}
		for _, line := range lines {
			if entry.pattern.MatchString(line.Text) {
				sign.Count++
				sign.Line = line
			}
		}
		if sign.Count > 0 {
			signs = append(signs, sign)
		}
	}
	return signs
}
