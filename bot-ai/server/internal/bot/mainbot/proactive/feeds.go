package proactive

import (
	"context"
	"encoding/xml"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// validFeed 公开资料仅允许无认证、无参数的 HTTPS 标准端口。
func validFeed(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && len(raw) <= 512 && u.Scheme == "https" && u.User == nil && u.Hostname() != "" && u.Port() == "" && u.RawQuery == "" && u.Fragment == "" && strings.Contains(u.Hostname(), ".") && net.ParseIP(u.Hostname()) == nil
}

// dialPublic 使用解析后核验过的公网 IPv4 建连，禁用代理和二次解析。
func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		v := ip.As4()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || v[0] == 0 || v[0] == 100 && v[1] >= 64 && v[1] < 128 || v[0] == 198 && (v[1] == 18 || v[1] == 19) || v[0] == 192 && v[1] == 0 {
			continue
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), port))
	}
	return nil, net.InvalidAddrError("订阅不可用")
}

// entry 仅解析公开标题、日期和摘要，不运行原文指令。
type entry struct {
	// Title 订阅条目标题。
	Title string `xml:"title"`
	// Link RSS 链接。
	Link string `xml:"-"`
	// URL Atom 链接。
	URL struct {
		// Href 为 Atom 的地址属性。
		Href string `xml:"href,attr"`
		// Text 为 RSS 的节点文本。
		Text string `xml:",chardata"`
	} `xml:"link"`
	// Date RSS 公开日期。
	Date string `xml:"pubDate"`
	// Updated Atom 更新时间。
	Updated string `xml:"updated"`
	// Summary Atom 摘要。
	Summary string `xml:"summary"`
	// Description RSS 摘要。
	Description string `xml:"description"`
}

// strip 清除订阅源标记和 Markdown 控制字符。
var strip = regexp.MustCompile("<[^>]*>|[!#*_<>\\[\\]()~\x60]|https?://\\S+")

// plain 限制公开片段长度，不拼接动态 Markdown。
func plain(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(strip.ReplaceAllString(html.UnescapeString(s), " ")), " "))
	return string(r[:min(n, len(r))])
}

// parseFeed 只使用最新一项，拒绝过期或没有发布日期的条目。
func parseFeed(raw []byte, source string, now time.Time) (entry, time.Time, bool) {
	var feed struct {
		// RSS 常规订阅。
		RSS []entry `xml:"channel>item"`
		// Atom 版本发布订阅。
		Atom []entry `xml:"entry"`
	}
	if xml.Unmarshal(raw, &feed) != nil {
		return entry{}, time.Time{}, false
	}
	var latest entry
	var published time.Time
	for _, e := range append(feed.Atom, feed.RSS...) {
		if plain(e.Title, 100) == "" {
			continue
		}
		for _, layout := range []string{time.RFC3339, time.RFC1123Z, time.RFC1123, time.RFC822Z} {
			at, err := time.Parse(layout, e.Date+e.Updated)
			if err != nil || at.After(now) || at.Before(now.AddDate(0, 0, -14)) {
				continue
			}
			if e.Link == "" {
				e.Link = e.URL.Href + strings.TrimSpace(e.URL.Text)
			}
			u, _ := url.Parse(source)
			l, err := url.Parse(e.Link)
			if err != nil || !validFeed(e.Link) || l.Host != u.Host {
				e.Link = source
			}
			if at.After(published) {
				latest = e
				published = at
			}
			break
		}
	}
	return latest, published, !published.IsZero()
}

// checkFeeds 逐一读取用户授权的订阅，不提交会话或身份信息。
func checkFeeds(ctx context.Context, j job) (string, string, string, bool) {
	tr := &http.Transport{DialContext: dialPublic, DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, source := range j.p.Feeds {
		if !validFeed(source) {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
		if err != nil {
			continue
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		raw, e := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if e != nil || resp.StatusCode != 200 {
			continue
		}
		item, at, ok := parseFeed(raw, source, time.Now())
		if !ok {
			continue
		}
		key := evidenceKey(item, source, at)
		if j.recent[key] {
			continue
		}
		body := "你关注的 " + req.URL.Hostname() + " 在 " + at.Format(time.DateOnly) + " 发布了「" + plain(item.Title, 100) + "」。"
		extra, matched := research(j, item)
		return body + extra, key, item.Link, matched
	}
	return "", "", "", false
}
