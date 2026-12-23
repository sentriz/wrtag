package checks

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
)

// OutputFormat selects how findings are written.
type OutputFormat int

const (
	OutputHuman OutputFormat = iota
	OutputJSON
	OutputJSONL
)

// WriteFindings writes findings in the requested format.
func WriteFindings(w io.Writer, findings []Finding, format OutputFormat) error {
	switch format {
	case OutputHuman:
		bw := bufio.NewWriter(w)
		for _, f := range findings {
			if f.Path != "" {
				fmt.Fprintf(bw, "%s: %s [%s/%s]\n", f.Path, f.Message, f.Check, f.Severity)
			} else {
				fmt.Fprintf(bw, "%s [%s/%s]\n", f.Message, f.Check, f.Severity)
			}
		}
		if err := bw.Flush(); err != nil {
			return fmt.Errorf("flush findings: %w", err)
		}
		return nil

	case OutputJSON:
		if findings == nil {
			findings = []Finding{}
		}
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(findings); err != nil {
			return fmt.Errorf("encode findings: %w", err)
		}
		return nil

	case OutputJSONL:
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		for _, f := range findings {
			if err := enc.Encode(f); err != nil {
				return fmt.Errorf("encode finding: %w", err)
			}
		}
		return nil

	default:
		return fmt.Errorf("unknown output format %d", format)
	}
}
