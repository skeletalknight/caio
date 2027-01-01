package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/skeletalknight/caio/internal/config"
	"github.com/skeletalknight/caio/internal/speech"
	"github.com/skeletalknight/caio/internal/ui"
)

// recognise sets up the recognition of speech on this machine or, with a recording, prints what was said.
func recognise(cfg config.Config, args []string) error {
	f := flag.NewFlagSet("speech", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	model := f.String("model", "", "")
	yes := f.Bool("yes", false, "")
	off := f.Bool("off", false, "")
	if err := f.Parse(args); err != nil || f.NArg() > 1 || *off && (f.NArg() > 0 || *model != "") {
		return errors.New("usage: caio speech [--model turbo|small|file] [--yes] [--off] [recording]")
	}
	switch {
	case *off:
		return ui.SpeechOff()
	case f.NArg() == 0:
		return ui.SetUpSpeech(*model, *yes)
	}
	now, _ := speech.Chosen(cfg.Speech)
	r, err := speech.Find(cmp.Or(*model, now, speech.Suited()))
	if err != nil {
		return err
	}
	text, err := r.Text(f.Arg(0), ui.Words(os.Getenv("CAIO_LANG"))+os.Getenv("CAIO_HINT"))
	if err != nil {
		return err
	}
	fmt.Println(text)
	return nil
}
