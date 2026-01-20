package truncate

import (
	"bytes"
	"encoding/json"
	"strings"

	"golang.org/x/net/html"
)

// HTMLTruncator implements content extraction for HTML.
// Instead of truncating HTML, it extracts meaningful content:
// title, description, main text, links, and headings.
type HTMLTruncator struct{}

// Truncate extracts meaningful content from HTML and returns it as structured JSON.
func (t *HTMLTruncator) Truncate(data []byte, maxSize int) (*Result, error) {
	maxSize = ValidateMaxSize(maxSize)

	// Parse HTML
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		// Fall back to text truncation for invalid HTML
		return (&TextTruncator{}).Truncate(data, maxSize)
	}

	// Reserve space for metadata (~200 bytes)
	textBudget := maxSize - 1000
	if textBudget < 0 {
		textBudget = maxSize / 2
	}

	// Extract structured content
	extracted := map[string]any{
		"__format":         "html_extracted",
		"title":            t.extractTitle(doc),
		"description":      t.extractMeta(doc, "description"),
		"main_text":        t.extractMainContent(doc, textBudget),
		"links":            t.extractLinks(doc, 20),
		"headings":         t.extractHeadings(doc),
		"__truncated":      true,
		"__original_bytes": len(data),
	}

	// Marshal to JSON
	result, err := json.Marshal(extracted)
	if err != nil {
		return nil, err
	}

	// If still too large, reduce content
	if len(result) > maxSize {
		extracted["main_text"] = t.extractMainContent(doc, maxSize/4)
		extracted["links"] = t.extractLinks(doc, 5)
		result, _ = json.Marshal(extracted)
	}

	return &Result{
		Data:         result,
		Truncated:    true,
		OriginalSize: len(data),
		Strategy:     "html_extract",
	}, nil
}

// extractTitle finds the page title.
func (t *HTMLTruncator) extractTitle(n *html.Node) string {
	var title string
	var crawler func(*html.Node)

	crawler = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "title" {
			if node.FirstChild != nil {
				title = node.FirstChild.Data
				return
			}
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			crawler(c)
		}
	}

	crawler(n)
	return strings.TrimSpace(title)
}

// extractMeta extracts a meta tag value.
func (t *HTMLTruncator) extractMeta(n *html.Node, name string) string {
	var content string
	var crawler func(*html.Node)

	crawler = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "meta" {
			var nameAttr, contentAttr string
			for _, attr := range node.Attr {
				switch attr.Key {
				case "name", "property":
					nameAttr = attr.Val
				case "content":
					contentAttr = attr.Val
				}
			}
			if strings.EqualFold(nameAttr, name) || strings.EqualFold(nameAttr, "og:"+name) {
				content = contentAttr
				return
			}
		}
		for c := node.FirstChild; c != nil; c = c.NextSibling {
			crawler(c)
		}
	}

	crawler(n)
	return strings.TrimSpace(content)
}

// extractMainContent extracts visible text content.
func (t *HTMLTruncator) extractMainContent(n *html.Node, maxLen int) string {
	var buf bytes.Buffer
	var crawler func(*html.Node)

	// Skip these tags entirely
	skipTags := map[string]bool{
		"script":   true,
		"style":    true,
		"noscript": true,
		"iframe":   true,
	}

	crawler = func(node *html.Node) {
		if buf.Len() >= maxLen {
			return
		}

		if node.Type == html.ElementNode && skipTags[node.Data] {
			return
		}

		if node.Type == html.TextNode {
			text := strings.TrimSpace(node.Data)
			if text != "" {
				if buf.Len() > 0 {
					buf.WriteByte(' ')
				}
				remaining := maxLen - buf.Len()
				if len(text) > remaining {
					buf.WriteString(text[:remaining])
					buf.WriteString("...")
					return
				}
				buf.WriteString(text)
			}
		}

		for c := node.FirstChild; c != nil; c = c.NextSibling {
			crawler(c)
		}
	}

	crawler(n)
	return strings.TrimSpace(buf.String())
}

// extractLinks extracts up to limit links from the document.
func (t *HTMLTruncator) extractLinks(n *html.Node, limit int) []map[string]string {
	links := []map[string]string{}
	var crawler func(*html.Node)

	crawler = func(node *html.Node) {
		if len(links) >= limit {
			return
		}

		if node.Type == html.ElementNode && node.Data == "a" {
			var href, text string
			for _, attr := range node.Attr {
				if attr.Key == "href" {
					href = attr.Val
					break
				}
			}
			if href != "" {
				// Get link text
				if node.FirstChild != nil && node.FirstChild.Type == html.TextNode {
					text = strings.TrimSpace(node.FirstChild.Data)
				}
				links = append(links, map[string]string{
					"href": href,
					"text": text,
				})
			}
		}

		for c := node.FirstChild; c != nil; c = c.NextSibling {
			crawler(c)
		}
	}

	crawler(n)
	return links
}

// extractHeadings extracts h1-h6 headings.
func (t *HTMLTruncator) extractHeadings(n *html.Node) []map[string]string {
	headings := []map[string]string{}
	var crawler func(*html.Node)

	headingTags := map[string]bool{
		"h1": true, "h2": true, "h3": true,
		"h4": true, "h5": true, "h6": true,
	}

	crawler = func(node *html.Node) {
		if node.Type == html.ElementNode && headingTags[node.Data] {
			if node.FirstChild != nil && node.FirstChild.Type == html.TextNode {
				text := strings.TrimSpace(node.FirstChild.Data)
				if text != "" {
					headings = append(headings, map[string]string{
						"level": node.Data,
						"text":  text,
					})
				}
			}
		}

		for c := node.FirstChild; c != nil; c = c.NextSibling {
			crawler(c)
		}
	}

	crawler(n)
	return headings
}
