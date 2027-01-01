package host

import (
	"regexp"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/model"
)

// Draft waits until the CLI shows its prompt box and puts a text into it without sending it.
func (h *Host) Draft(name string, cli model.CLI, text string) {
	ready := map[model.CLI]string{model.Claude: "❯", model.Codex: "›", model.Agy: ">"}[cli]
	// The user may have to sign in or answer a question first. After half an hour the text would only be a surprise.
	var seen time.Time // since when the prompt box is there
	for began := time.Now(); time.Since(began) < 30*time.Minute; {
		if time.Since(began) < 30*time.Second {
			time.Sleep(200 * time.Millisecond)
		} else {
			time.Sleep(time.Second)
		}
		screen, err := h.tmux.Run("capture-pane", "-p", "-t", "="+name+":")
		if err != nil {
			return
		}
		// Questions before the prompt box, such as sign-in, trust or an update, use the same arrow in front of a numbered
		// answer. The user has to answer them first.
		if !strings.Contains(screen, ready) || strings.Contains(screen, "rust th") || menu.MatchString(screen) {
			seen = time.Time{}
		} else if seen.IsZero() {
			seen = time.Now()
		} else if time.Since(seen) > time.Second {
			_ = h.paste(name, text)
			return
		}
	}
}

var menu = regexp.MustCompile(`[❯›>]\s*\d+\. `)

func (h *Host) paste(name, text string) error {
	buffer := "caio-" + randomID()
	c := h.tmux.Command("load-buffer", "-b", buffer, "-")
	c.Stdin = strings.NewReader(text)
	if err := c.Run(); err != nil {
		return err
	}
	// -p marks the text as pasted, so its line breaks do not send it.
	_, err := h.tmux.Run("paste-buffer", "-d", "-p", "-b", buffer, "-t", "="+name+":")
	return err
}
