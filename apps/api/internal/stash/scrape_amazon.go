package stash

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

const amazonBlockedWarning = "Amazon blocked the preview. You can enter the product details yourself."

var amazonProductPath = regexp.MustCompile(`(?i)^/(?:([^/]+)/dp|dp|gp/product)/([a-z0-9]{10})(?:/|$)`)

func isAmazonUS(link *url.URL) bool {
	host := strings.ToLower(strings.TrimSuffix(link.Hostname(), "."))
	return host == "amazon.com" || host == "www.amazon.com"
}

func amazonProductURL(link *url.URL) (*url.URL, string) {
	if !isAmazonUS(link) {
		return link, ""
	}
	match := amazonProductPath.FindStringSubmatch(link.Path)
	if match == nil {
		return link, ""
	}
	// Fetch the ASIN directly. The item editor still saves the original link.
	canonical := *link
	canonical.Path = "/dp/" + strings.ToUpper(match[2])
	canonical.RawPath = ""
	canonical.RawQuery = ""
	canonical.ForceQuery = false
	canonical.Fragment = ""
	canonical.RawFragment = ""
	slug := strings.Join(strings.Fields(strings.ReplaceAll(match[1], "-", " ")), " ")
	title := []rune(slug)
	return &canonical, string(title[:min(len(title), 200)])
}

type amazonMetadata struct {
	metadata
	priceDepth int
}

func (result *amazonMetadata) readElement(parser *html.Tokenizer, base *url.URL, tag string, attrs map[string]string) (blocked bool) {
	id := attrs["id"]
	switch {
	case tag == "form" && strings.Contains(strings.ToLower(attrs["action"]), "/validatecaptcha"):
		return true
	case tag == "div":
		switch {
		case result.priceDepth > 0, id == "desktop_unifiedPrice", id == "apex_desktop",
			id == "corePrice_feature_div", id == "corePriceDisplay_desktop_feature_div":
			result.priceDepth++
		}
	case (tag == "span" || tag == "h1") && id == "productTitle" && result.Title == "":
		result.Title = readElementText(parser, tag)
	case tag == "img" && (id == "landingImage" || id == "imgBlkFront") && result.ImageURL == "":
		result.ImageURL = firstNonempty(imageURL(base, attrs["data-old-hires"]), imageURL(base, attrs["src"]))
	case tag == "span" && result.PriceCents == nil:
		switch id {
		case "priceblock_ourprice", "priceblock_dealprice":
			result.PriceCents = parseAmazonPrice(readElementText(parser, tag))
		default:
			if result.priceDepth == 0 {
				break
			}
			classes := strings.Fields(attrs["class"])
			if slices.Contains(classes, "priceToPay") || slices.Contains(classes, "apex-pricetopay-value") {
				result.PriceCents = readAmazonPrice(parser)
			}
		}
	}
	return false
}

func readAmazonPrice(parser *html.Tokenizer) *int64 {
	// Amazon repeats the visual price in nested spans. Read its accessible copy.
	depth := 1
	for depth > 0 {
		switch parser.Next() {
		case html.ErrorToken:
			return nil
		case html.StartTagToken:
			token := parser.Token()
			if token.Data != "span" {
				continue
			}
			for _, attr := range token.Attr {
				if attr.Key == "class" && slices.Contains(strings.Fields(attr.Val), "a-offscreen") {
					return parseAmazonPrice(readElementText(parser, "span"))
				}
			}
			depth++
		case html.EndTagToken:
			if name, _ := parser.TagName(); string(name) == "span" {
				depth--
			}
		}
	}
	return nil
}

func parseAmazonPrice(raw string) *int64 {
	if !strings.HasPrefix(raw, "$") {
		return nil
	}
	return parsePrice(raw)
}
