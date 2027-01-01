// Package show gives agents a tool to show the user a file: a picture, a PDF or a document. On a phone a path means nothing.
//
// It is a server of the Model Context Protocol on standard input and output, which caio adds to the sessions it starts and to
// nothing else. The tool itself only tells the agent whether the file can be shown. The phone learns of it from the
// conversation, where the CLI records the call.
package show

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/skeletalknight/caio/internal/host"
)

// What the agents are told. Without the instructions they use the tool only when the user asks to see something; measured
// on 2027-01-01, see docs/ai.
const (
	instructions = "The user often follows this session on a phone, where paths on this computer cannot be opened. When you have created or changed a picture, a PDF or another document that the user will want to look at, call show_file once it is finished, without being asked. Do not show source code, or the same version of a file twice."
	description  = "Show the user a file: a picture, a PDF or another document you have made, changed or found for them. It appears in the conversation on their phone. Not for source code."
)

type request struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params struct {
		Version   string `json:"protocolVersion"`
		Name      string `json:"name"`
		Arguments struct {
			Path string `json:"path"`
		} `json:"arguments"`
	} `json:"params"`
}

type object = map[string]any

// Serve answers until in ends.
func Serve(version string, in io.Reader, out io.Writer) error {
	enc := json.NewEncoder(out)
	lines := bufio.NewScanner(in)
	lines.Buffer(nil, 4<<20)
	for lines.Scan() {
		var r request
		if json.Unmarshal(lines.Bytes(), &r) != nil || len(r.ID) == 0 { // notices need no answer
			continue
		}
		reply := object{"jsonrpc": "2.0", "id": r.ID}
		if result := answer(version, r); result != nil {
			reply["result"] = result
		} else {
			reply["error"] = object{"code": -32601, "message": "unknown method " + r.Method}
		}
		if err := enc.Encode(reply); err != nil {
			return err
		}
	}
	return lines.Err()
}

func answer(version string, r request) any {
	switch r.Method {
	case "initialize":
		return object{"protocolVersion": r.Params.Version, "capabilities": object{"tools": object{}}, "serverInfo": object{"name": "caio", "version": version}, "instructions": instructions}
	case "ping":
		return object{}
	case "tools/list":
		return object{"tools": []object{{"name": "show_file", "description": description,
			"inputSchema": object{"type": "object", "required": []string{"path"}, "properties": object{
				"path":    object{"type": "string", "description": "Absolute path of the file"},
				"caption": object{"type": "string", "description": "What it is, in a few words and in the language of the user"},
			}},
			"annotations": object{"title": "Show a file", "readOnlyHint": true, "openWorldHint": false},
		}}}
	case "tools/call":
		if r.Params.Name != "show_file" {
			return result("unknown tool "+r.Params.Name, true)
		}
		dir, _ := os.Getwd()
		if err := host.Showable(r.Params.Arguments.Path, dir); err != nil {
			return result(fmt.Sprintf("It was not shown: %v.", err), true)
		}
		return result("It is in the conversation on the user's phone now.", false)
	}
	return nil
}

func result(text string, failed bool) object {
	return object{"content": []object{{"type": "text", "text": text}}, "isError": failed}
}
