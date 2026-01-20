package truncate

import (
	"bytes"
	"encoding/xml"
	"io"
)

// XMLTruncator implements structure-preserving truncation for XML content.
// It attempts to keep the XML well-formed while truncating content.
type XMLTruncator struct{}

// Truncate performs structure-aware XML truncation.
// It truncates at element boundaries to maintain well-formed XML.
func (t *XMLTruncator) Truncate(data []byte, maxSize int) (*Result, error) {
	maxSize = ValidateMaxSize(maxSize)

	if len(data) <= maxSize {
		return &Result{
			Data:         data,
			Truncated:    false,
			OriginalSize: len(data),
			Strategy:     "xml_passthrough",
		}, nil
	}

	// Try to parse and truncate intelligently
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var output bytes.Buffer
	var elementStack []string
	depth := 0
	marker := []byte("<!-- [truncated] -->")

	// Reserve space for closing tags and marker
	budget := maxSize - 200

	for {
		if output.Len() > budget {
			break
		}

		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			// Fall back to text truncation for invalid XML
			return (&TextTruncator{}).Truncate(data, maxSize)
		}

		switch t := token.(type) {
		case xml.StartElement:
			elementStack = append(elementStack, t.Name.Local)
			depth++

			// Write start element
			output.WriteString("<")
			output.WriteString(t.Name.Local)

			// Write attributes
			for _, attr := range t.Attr {
				output.WriteString(" ")
				output.WriteString(attr.Name.Local)
				output.WriteString(`="`)
				xml.EscapeText(&output, []byte(attr.Value))
				output.WriteString(`"`)
			}
			output.WriteString(">")

		case xml.EndElement:
			if depth > 0 {
				depth--
				if len(elementStack) > 0 {
					elementStack = elementStack[:len(elementStack)-1]
				}
			}
			output.WriteString("</")
			output.WriteString(t.Name.Local)
			output.WriteString(">")

		case xml.CharData:
			// Limit text content length
			text := bytes.TrimSpace(t)
			if len(text) > 0 {
				if len(text) > 500 {
					text = text[:500]
					text = append(text, []byte("...")...)
				}
				xml.EscapeText(&output, text)
			}

		case xml.Comment:
			// Skip comments to save space
			continue

		case xml.ProcInst:
			output.WriteString("<?")
			output.WriteString(t.Target)
			if len(t.Inst) > 0 {
				output.WriteString(" ")
				output.Write(t.Inst)
			}
			output.WriteString("?>")
		}
	}

	// Add truncation marker
	output.Write(marker)

	// Close any open elements
	for i := len(elementStack) - 1; i >= 0; i-- {
		output.WriteString("</")
		output.WriteString(elementStack[i])
		output.WriteString(">")
	}

	return &Result{
		Data:         output.Bytes(),
		Truncated:    true,
		OriginalSize: len(data),
		Strategy:     "xml_structure",
	}, nil
}
