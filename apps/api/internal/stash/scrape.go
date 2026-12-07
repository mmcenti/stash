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
	Title      string `json:"title"`
	ImageURL   string `json:"image_url"`
	PriceCents *int64 `json:"price_cents"`
	Warning    string `json:"warning,omitempty"`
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
	Timeout:   3 * time.Second,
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
	req, err := http.NewRequestWithContext(r.Context(), "GET", u.String(), nil)
	if err != nil {
		invalid(w, "Enter a valid product link.")
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/145.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
	result := metadata{Warning: "This site didn’t share product details. You can fill them in yourself."}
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
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		result = extractMetadata(io.LimitReader(resp.Body, 2<<20), resp.Request.URL)
		if result.Title == "" || result.ImageURL == "" || result.PriceCents == nil {
			result.Warning = "Some details may be missing. You can fill them in yourself."
		}
	}
	writeJSON(w, 200, result)
}

func extractMetadata(body io.Reader, base *url.URL) metadata {
	var og, product metadata
	parser := html.NewTokenizer(body)
	for {
		token := parser.Next()
		if token == html.ErrorToken {
			break
		}
		if token != html.StartTagToken && token != html.SelfClosingTagToken {
			continue
		}
		element := parser.Token()
		attrs := make(map[string]string, len(element.Attr))
		for _, attr := range element.Attr {
			attrs[attr.Key] = attr.Val
		}
		key := strings.ToLower(attrs["property"])
		if key == "" {
			key = strings.ToLower(attrs["name"])
		}
		content := strings.TrimSpace(attrs["content"])
		switch {
		case element.Data == "meta":
			switch key {
			case "og:title":
				if og.Title == "" {
					og.Title = content
				}
			case "og:image", "og:image:url", "og:image:secure_url":
				if og.ImageURL == "" {
					og.ImageURL = imageURL(base, content)
				}
			case "og:price:amount", "product:price:amount":
				if og.PriceCents == nil {
					og.PriceCents = parsePrice(content)
				}
			}
		case element.Data == "script" && strings.EqualFold(strings.TrimSpace(attrs["type"]), "application/ld+json"):
			if parser.Next() == html.TextToken {
				var value any
				decoder := json.NewDecoder(strings.NewReader(string(parser.Text())))
				decoder.UseNumber()
				if decoder.Decode(&value) == nil {
					mergeMetadata(&product, scanProducts(base, value))
				}
			}
		}
	}
	mergeMetadata(&og, product)
	return og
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

func scanProducts(base *url.URL, data any) metadata {
	var found metadata
	switch v := data.(type) {
	case []any:
		for _, child := range v {
			mergeMetadata(&found, scanProducts(base, child))
		}
	case map[string]any:
		if hasProductType(v["@type"]) {
			title, _ := v["name"].(string)
			found = metadata{Title: strings.TrimSpace(title), ImageURL: imageURL(base, imageValue(v["image"])), PriceCents: offerPrice(v["offers"])}
		}
		mergeMetadata(&found, scanProducts(base, v["@graph"]))
		mergeMetadata(&found, scanProducts(base, v["mainEntity"]))
	}
	return found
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
	if raw == "" {
		return ""
	}
	resolved, err := base.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	if _, err := webURL(resolved.String()); err != nil {
		return ""
	}
	return resolved.String()
}

func offerPrice(v any) *int64 {
	switch value := v.(type) {
	case map[string]any:
		for _, key := range []string{"price", "lowPrice"} {
			switch amount := value[key].(type) {
			case string:
				if parsed := parsePrice(amount); parsed != nil {
					return parsed
				}
			case json.Number:
				if parsed := parsePrice(amount.String()); parsed != nil {
					return parsed
				}
			}
		}
		return offerPrice(value["offers"])
	case []any:
		for _, entry := range value {
			if price := offerPrice(entry); price != nil {
				return price
			}
		}
	}
	return nil
}

var decimalPrice = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,2})?$`)

func parsePrice(raw string) *int64 {
	raw = strings.TrimSpace(raw)
	if !decimalPrice.MatchString(raw) {
		return nil
	}
	whole, fraction, _ := strings.Cut(raw, ".")
	cents, _ := strconv.ParseInt(whole+(fraction + "00")[:2], 10, 64)
	return &cents
}
