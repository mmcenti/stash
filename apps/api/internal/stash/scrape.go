package stash

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

type metadata struct {
	Title          string `json:"title"`
	SuggestedTitle string `json:"suggested_title,omitempty"`
	ImageURL       string `json:"image_url"`
	PriceCents     *int64 `json:"price_cents"`
	Warning        string `json:"warning,omitempty"`
}

var blockedIP = errors.New("address is not publicly routable")

// Include carrier-grade NAT, reserved addresses and IPv6 transition networks.
var blockedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}
var globalIPv6 = netip.MustParsePrefix("2000::/3")

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || (ip.Is6() && !globalIPv6.Contains(ip)) {
		return false
	}
	for _, prefix := range blockedNetworks {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func scrapeURL(raw string) (*url.URL, error) {
	u, err := webURL(raw)
	if err != nil {
		return nil, err
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if loopback(host) || strings.HasSuffix(host, ".localhost") {
		return nil, blockedIP
	}
	if ip, err := netip.ParseAddr(host); err == nil && !publicIP(ip) {
		return nil, blockedIP
	}
	return u, nil
}

func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, errors.New("host has no addresses")
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, blockedIP
		}
	}
	// Dial the vetted address directly so DNS is never resolved again at connection time.
	dialer := &net.Dialer{}
	for _, ip := range ips {
		var conn net.Conn
		conn, err = dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, err
}

var scraper = &http.Client{
	Timeout:   8 * time.Second,
	Transport: &http.Transport{DialContext: publicDial, DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		_, err := scrapeURL(req.URL.String())
		return err
	},
}

func (a *App) scrape(w http.ResponseWriter, r *http.Request) {
	var input struct {
		URL string `json:"url"`
	}
	if !decode(w, r, &input, false) {
		return
	}
	u, err := scrapeURL(strings.TrimSpace(input.URL))
	if err != nil || len(input.URL) > 4096 {
		invalid(w, "Enter a public HTTP or HTTPS product link.")
		return
	}
	fetchURL, amazonSlug := amazonProductURL(u)
	req, err := http.NewRequestWithContext(r.Context(), "GET", fetchURL.String(), nil)
	if err != nil {
		invalid(w, "Enter a valid product link.")
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/145.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	req.Header.Set("Accept-Language", "en-US,en;q=0.8")
	result := metadata{Warning: "Stash couldn’t load the product page. You can enter the details yourself."}
	resp, err := scraper.Do(req)
	if err != nil {
		if errors.Is(err, blockedIP) {
			invalid(w, "Enter a public HTTP or HTTPS product link.")
			return
		}
		writeJSON(w, 200, result)
		return
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		result = extractMetadata(io.LimitReader(resp.Body, 4<<20), resp.Request.URL)
		if result.Warning == "" {
			result.Warning = missingMetadataWarning(result)
		}
	case isAmazonUS(resp.Request.URL) && (resp.StatusCode == 403 || resp.StatusCode == 429 || resp.StatusCode == 503):
		result = metadata{Warning: amazonBlockedWarning}
	}
	if result.Warning == amazonBlockedWarning && amazonSlug != "" {
		result.SuggestedTitle = amazonSlug
		result.Warning = "Amazon blocked the preview. Check the title suggested from the link and add an image or price."
	}
	writeJSON(w, 200, result)
}

func missingMetadataWarning(result metadata) string {
	var missing []string
	if result.Title == "" {
		missing = append(missing, "title")
	}
	if result.ImageURL == "" {
		missing = append(missing, "image")
	}
	if result.PriceCents == nil {
		missing = append(missing, "price")
	}
	switch len(missing) {
	case 0:
		return ""
	case 1, 2:
		return "You can add the missing " + strings.Join(missing, " and ") + " yourself."
	default:
		return "This page didn’t provide product details. You can enter them yourself."
	}
}

func extractMetadata(body io.Reader, base *url.URL) metadata {
	var og, twitter metadata
	var amazon amazonMetadata
	var product productMetadata
	var secureImage, pageTitle string
	var ogPrice, ogCurrency, productPrice, productCurrency string
	amazonUS := isAmazonUS(base)
	parser := html.NewTokenizer(body)
	for {
		token := parser.Next()
		if token == html.ErrorToken {
			break
		}
		if token == html.EndTagToken && amazon.priceDepth > 0 {
			if tag, _ := parser.TagName(); string(tag) == "div" {
				amazon.priceDepth--
			}
		}
		if token != html.StartTagToken && token != html.SelfClosingTagToken {
			continue
		}
		element := parser.Token()
		attrs := make(map[string]string, len(element.Attr))
		for _, attr := range element.Attr {
			attrs[attr.Key] = attr.Val
		}
		switch {
		case element.Data == "meta":
			key := strings.ToLower(firstNonempty(attrs["property"], attrs["name"]))
			content := strings.TrimSpace(attrs["content"])
			switch key {
			case "og:title":
				og.Title = firstNonempty(og.Title, content)
			case "og:image", "og:image:url":
				og.ImageURL = firstNonempty(og.ImageURL, imageURL(base, content))
			case "og:image:secure_url":
				secureImage = firstNonempty(secureImage, imageURL(base, content))
			case "og:price:amount":
				ogPrice = firstNonempty(ogPrice, content)
			case "og:price:currency":
				ogCurrency = firstNonempty(ogCurrency, content)
			case "product:price:amount":
				productPrice = firstNonempty(productPrice, content)
			case "product:price:currency":
				productCurrency = firstNonempty(productCurrency, content)
			case "twitter:title":
				twitter.Title = firstNonempty(twitter.Title, content)
			case "twitter:image", "twitter:image:src":
				twitter.ImageURL = firstNonempty(twitter.ImageURL, imageURL(base, content))
			}
		case token != html.StartTagToken && element.Data != "img":
			continue
		case element.Data == "title" && pageTitle == "":
			pageTitle = readElementText(parser, "title")
		case element.Data == "script" && strings.EqualFold(strings.TrimSpace(attrs["type"]), "application/ld+json"):
			if parser.Next() == html.TextToken {
				var value any
				decoder := json.NewDecoder(strings.NewReader(string(parser.Text())))
				decoder.UseNumber()
				if decoder.Decode(&value) == nil {
					scanProducts(base, value, &product)
				}
			}
		case amazonUS:
			if amazon.readElement(parser, base, element.Data, attrs) {
				return metadata{Warning: amazonBlockedWarning}
			}
		}
	}
	og.ImageURL = firstNonempty(secureImage, og.ImageURL)
	og.PriceCents = priceInUSD(productPrice, firstNonempty(productCurrency, ogCurrency))
	if og.PriceCents == nil {
		og.PriceCents = priceInUSD(ogPrice, firstNonempty(ogCurrency, productCurrency))
	}
	result := amazon.metadata
	if product.matchesPage {
		mergeMetadata(&result, product.metadata)
	}
	mergeMetadata(&result, og)
	mergeMetadata(&result, product.metadata)
	mergeMetadata(&result, twitter)
	if !amazonUS || result.ImageURL != "" || result.PriceCents != nil {
		result.Title = firstNonempty(result.Title, pageTitle)
	}
	return result
}

func firstNonempty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func readElementText(parser *html.Tokenizer, tag string) string {
	var content strings.Builder
	depth := 1
	for depth > 0 {
		switch parser.Next() {
		case html.ErrorToken:
			return ""
		case html.TextToken:
			content.Write(parser.Text())
		case html.StartTagToken:
			if name, _ := parser.TagName(); string(name) == tag {
				depth++
			}
		case html.EndTagToken:
			if name, _ := parser.TagName(); string(name) == tag {
				depth--
			}
		}
	}
	return strings.Join(strings.Fields(content.String()), " ")
}

func mergeMetadata(target *metadata, other metadata) {
	if target.Title == "" {
		target.Title = other.Title
	}
	if target.ImageURL == "" {
		target.ImageURL = other.ImageURL
	}
	if target.PriceCents == nil {
		target.PriceCents = other.PriceCents
	}
}

type productMetadata struct {
	metadata
	matchesPage bool
	score       int
}

func scanProducts(base *url.URL, data any, best *productMetadata) {
	switch v := data.(type) {
	case []any:
		for _, child := range v {
			scanProducts(base, child, best)
		}
	case map[string]any:
		if hasProductType(v["@type"]) {
			product := readProduct(base, v)
			if product.score > best.score {
				*best = product
			}
		}
		scanProducts(base, v["@graph"], best)
		scanProducts(base, v["mainEntity"], best)
	}
}

func readProduct(base *url.URL, data map[string]any) productMetadata {
	var product productMetadata
	if raw, ok := data["url"].(string); ok && raw != "" {
		link, err := base.Parse(raw)
		if err != nil || !strings.EqualFold(link.Host, base.Host) ||
			strings.TrimRight(link.Path, "/") != strings.TrimRight(base.Path, "/") {
			return product
		}
		product.matchesPage = true
	}
	title, _ := data["name"].(string)
	product.Title = strings.TrimSpace(title)
	product.ImageURL = imageURL(base, imageValue(data["image"]))
	product.PriceCents = offerPrice(data["offers"], "")
	for _, found := range []bool{product.Title != "", product.ImageURL != "", product.PriceCents != nil} {
		if found {
			product.score++
		}
	}
	if product.matchesPage && product.score > 0 {
		product.score += 4
	}
	return product
}

func hasProductType(value any) bool {
	switch v := value.(type) {
	case string:
		return v == "Product" || v == "https://schema.org/Product" || v == "http://schema.org/Product"
	case []any:
		for _, child := range v {
			if hasProductType(child) {
				return true
			}
		}
	}
	return false
}

func imageValue(v any) string {
	switch value := v.(type) {
	case string:
		return value
	case []any:
		for _, entry := range value {
			if image := imageValue(entry); image != "" {
				return image
			}
		}
	case map[string]any:
		if address, ok := value["url"].(string); ok {
			return address
		}
		if address, ok := value["contentUrl"].(string); ok {
			return address
		}
	}
	return ""
}

func imageURL(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	resolved, err := base.Parse(raw)
	if err != nil {
		return ""
	}
	if _, err := webURL(resolved.String()); err != nil {
		return ""
	}
	return resolved.String()
}

func offerPrice(v any, currency string) *int64 {
	switch value := v.(type) {
	case map[string]any:
		if explicit, ok := value["priceCurrency"].(string); ok && explicit != "" {
			currency = explicit
		}
		for _, key := range []string{"price", "lowPrice"} {
			switch amount := value[key].(type) {
			case string:
				if parsed := priceInUSD(amount, currency); parsed != nil {
					return parsed
				}
			case json.Number:
				if parsed := priceInUSD(amount.String(), currency); parsed != nil {
					return parsed
				}
			}
		}
		return offerPrice(value["offers"], currency)
	case []any:
		for _, entry := range value {
			if price := offerPrice(entry, currency); price != nil {
				return price
			}
		}
	}
	return nil
}

var decimalPrice = regexp.MustCompile(`^([0-9]{1,12}|[0-9]{1,3}(,[0-9]{3}){1,3})(\.[0-9]{1,2}0*)?$`)

func priceInUSD(raw, currency string) *int64 {
	if currency = strings.TrimSpace(currency); currency != "" && !strings.EqualFold(currency, "USD") {
		return nil
	}
	return parsePrice(raw)
}

func parsePrice(raw string) *int64 {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "$"))
	if !decimalPrice.MatchString(raw) {
		return nil
	}
	raw = strings.ReplaceAll(raw, ",", "")
	whole, fraction, _ := strings.Cut(raw, ".")
	cents, _ := strconv.ParseInt(whole+(fraction + "00")[:2], 10, 64)
	return &cents
}
