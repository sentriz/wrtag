package musicbrainz

import (
	"cmp"
	"context"
	"crypto/md5" //nolint:gosec // MusicBrainz HTTP Digest auth uses MD5
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/time/rate"
)

const (
	collectionPageLimit = 100
	collectionChunkSize = 200
)

// Collection describes a MusicBrainz user collection.
type Collection struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	EntityType string `json:"entity-type"`
	Count      int    `json:"count"`
}

// UserClient calls authenticated MusicBrainz user endpoints with HTTP Digest auth.
type UserClient struct {
	BaseURL    string
	HTTPClient *http.Client
	Limiter    *rate.Limiter
	Username   string
	Password   string
}

// IsUUID reports whether s is a MusicBrainz UUID.
func IsUUID(s string) bool {
	return uuidExpr.MatchString(s)
}

// Collections lists the authenticated user's collections.
func (c *UserClient) Collections(ctx context.Context) ([]Collection, error) {
	u, err := c.collectionURL()
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("fmt", "json")
	u.RawQuery = q.Encode()

	var resp struct {
		Collections []Collection `json:"collections"`
	}
	if err := c.getJSON(ctx, u.String(), &resp); err != nil {
		return nil, fmt.Errorf("list collections: %w", err)
	}
	return resp.Collections, nil
}

// ResolveReleaseCollection validates collectionID, or returns the first release
// collection on the authenticated account when collectionID is empty.
func (c *UserClient) ResolveReleaseCollection(ctx context.Context, collectionID string) (string, error) {
	collectionID = strings.ToLower(strings.TrimSpace(collectionID))
	if collectionID != "" {
		if !IsUUID(collectionID) {
			return "", fmt.Errorf("invalid collection ID %q: not a UUID", collectionID)
		}
		return collectionID, nil
	}

	collections, err := c.Collections(ctx)
	if err != nil {
		return "", err
	}
	for _, collection := range collections {
		if !strings.EqualFold(collection.EntityType, "release") {
			continue
		}
		id := strings.ToLower(strings.TrimSpace(collection.ID))
		if !IsUUID(id) {
			return "", fmt.Errorf("invalid collection ID %q from account: not a UUID", collection.ID)
		}
		return id, nil
	}
	return "", errors.New("no release collection found on account")
}

// CollectionReleases returns all release IDs in the collection, paged by 100.
func (c *UserClient) CollectionReleases(ctx context.Context, collectionID string) ([]string, error) {
	if err := validateCollectionID(collectionID); err != nil {
		return nil, err
	}

	var ids []string
	seen := map[string]struct{}{}
	for offset := 0; ; {
		u, err := url.Parse(joinPath(c.BaseURL, "collection", collectionID, "releases"))
		if err != nil {
			return nil, fmt.Errorf("parse collection releases url: %w", err)
		}
		q := u.Query()
		q.Set("fmt", "json")
		q.Set("limit", strconv.Itoa(collectionPageLimit))
		q.Set("offset", strconv.Itoa(offset))
		u.RawQuery = q.Encode()

		var page struct {
			Releases []struct {
				ID string `json:"id"`
			} `json:"releases"`
			Count        int `json:"count"`
			ReleaseCount int `json:"release-count"`
		}
		if err := c.getJSON(ctx, u.String(), &page); err != nil {
			return nil, fmt.Errorf("get collection releases: %w", err)
		}
		for _, release := range page.Releases {
			if release.ID == "" {
				continue
			}
			if _, ok := seen[release.ID]; ok {
				continue
			}
			seen[release.ID] = struct{}{}
			ids = append(ids, release.ID)
		}

		total := max(page.Count, page.ReleaseCount)
		if len(page.Releases) < collectionPageLimit || (total > 0 && len(ids) >= total) {
			break
		}
		offset += len(page.Releases)
	}
	return ids, nil
}

// AddCollectionReleases adds releases to the collection in chunks of 200.
func (c *UserClient) AddCollectionReleases(ctx context.Context, collectionID string, releaseIDs []string) error {
	return c.editCollectionReleases(ctx, http.MethodPut, collectionID, releaseIDs)
}

// RemoveCollectionReleases removes releases from the collection in chunks of 200.
func (c *UserClient) RemoveCollectionReleases(ctx context.Context, collectionID string, releaseIDs []string) error {
	return c.editCollectionReleases(ctx, http.MethodDelete, collectionID, releaseIDs)
}

func (c *UserClient) editCollectionReleases(ctx context.Context, method, collectionID string, releaseIDs []string) error {
	if err := validateCollectionID(collectionID); err != nil {
		return err
	}
	ids, err := normalizeReleaseIDs(releaseIDs)
	if err != nil {
		return err
	}
	for chunk := range slices.Chunk(ids, collectionChunkSize) {
		u, err := url.Parse(joinPath(c.BaseURL, "collection", collectionID, "releases", strings.Join(chunk, ";")))
		if err != nil {
			return fmt.Errorf("parse collection releases url: %w", err)
		}
		q := u.Query()
		q.Set("fmt", "json")
		u.RawQuery = q.Encode()

		resp, err := c.do(ctx, method, u.String())
		if err != nil {
			return fmt.Errorf("edit collection releases: %w", err)
		}
		resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			return fmt.Errorf("musicbrainz returned non 2xx: %w", StatusError(resp.StatusCode))
		}
	}
	return nil
}

func normalizeReleaseIDs(releaseIDs []string) ([]string, error) {
	var ids []string
	seen := map[string]struct{}{}
	for _, id := range releaseIDs {
		id = strings.ToLower(strings.TrimSpace(id))
		if id == "" {
			continue
		}
		if !IsUUID(id) {
			return nil, fmt.Errorf("invalid release ID %q: not a UUID", id)
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids, nil
}

func validateCollectionID(collectionID string) error {
	if !IsUUID(collectionID) {
		return fmt.Errorf("invalid collection ID %q: not a UUID", collectionID)
	}
	return nil
}

func (c *UserClient) collectionURL() (*url.URL, error) {
	if c.BaseURL == "" {
		return nil, errors.New("no musicbrainz base url provided")
	}
	u, err := url.Parse(joinPath(c.BaseURL, "collection"))
	if err != nil {
		return nil, fmt.Errorf("parse collection url: %w", err)
	}
	return u, nil
}

func (c *UserClient) getJSON(ctx context.Context, rawURL string, dest any) error {
	resp, err := c.do(ctx, http.MethodGet, rawURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("musicbrainz returned non 2xx: %w", StatusError(resp.StatusCode))
	}
	if err := json.NewDecoder(resp.Body).Decode(dest); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func (c *UserClient) do(ctx context.Context, method, rawURL string) (*http.Response, error) {
	if c.Username == "" {
		return nil, errors.New("no musicbrainz username provided")
	}
	if c.Password == "" {
		return nil, errors.New("no musicbrainz password provided")
	}

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}

	var authHeader string
	for attempt := 1; attempt <= 2; attempt++ {
		if c.Limiter != nil {
			if err := c.Limiter.Wait(ctx); err != nil {
				return nil, fmt.Errorf("wait rate limit: %w", err)
			}
		}
		req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
		if err != nil {
			return nil, fmt.Errorf("create request: %w", err)
		}
		if authHeader != "" {
			req.Header.Set("Authorization", authHeader)
		}

		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("request: %w", err)
		}
		if resp.StatusCode != http.StatusUnauthorized || authHeader != "" {
			return resp, nil
		}

		challengeHeader := resp.Header.Get("WWW-Authenticate")
		resp.Body.Close()
		challenge, err := parseDigestChallenge(challengeHeader)
		if err != nil {
			return nil, fmt.Errorf("parse digest challenge: %w", err)
		}
		authHeader, err = digestAuthorization(challenge, c.Username, c.Password, method, req.URL.RequestURI())
		if err != nil {
			return nil, fmt.Errorf("build digest authorization: %w", err)
		}
	}
	return nil, errors.New("too many authentication attempts")
}

func parseDigestChallenge(header string) (map[string]string, error) {
	header = strings.TrimSpace(header)
	const prefix = "digest "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return nil, fmt.Errorf("not a digest challenge %q", header)
	}

	rest := header[len(prefix):]
	params := map[string]string{}
	for {
		rest = strings.TrimLeft(rest, " \t,")
		if rest == "" {
			break
		}
		eq := strings.IndexByte(rest, '=')
		if eq <= 0 {
			return nil, fmt.Errorf("invalid digest challenge %q", header)
		}
		key := strings.ToLower(strings.TrimSpace(rest[:eq]))
		rest = rest[eq+1:]

		var value string
		if rest != "" && rest[0] == '"' {
			var sb strings.Builder
			closed := false
			i := 1
			for i < len(rest) {
				switch rest[i] {
				case '\\':
					if i+1 < len(rest) {
						sb.WriteByte(rest[i+1])
						i += 2
						continue
					}
				case '"':
					closed = true
					i++
				default:
					sb.WriteByte(rest[i])
					i++
					continue
				}
				break
			}
			if !closed {
				return nil, fmt.Errorf("invalid digest challenge %q", header)
			}
			value = sb.String()
			rest = rest[i:]
		} else {
			end := strings.IndexAny(rest, ", \t")
			if end == -1 {
				value, rest = rest, ""
			} else {
				value, rest = rest[:end], rest[end:]
			}
		}
		params[key] = value
	}
	if params["realm"] == "" || params["nonce"] == "" {
		return nil, fmt.Errorf("digest challenge missing realm or nonce")
	}
	return params, nil
}

func digestAuthorization(challenge map[string]string, username, password, method, uri string) (string, error) {
	realm, nonce := challenge["realm"], challenge["nonce"]
	algorithm := cmp.Or(challenge["algorithm"], "MD5")
	switch strings.ToLower(algorithm) {
	case "md5", "md5-sess":
	default:
		return "", fmt.Errorf("unsupported digest algorithm %q", algorithm)
	}

	var qop string
	if rawQOP := challenge["qop"]; rawQOP != "" {
		for _, option := range strings.Split(rawQOP, ",") {
			if strings.EqualFold(strings.TrimSpace(option), "auth") {
				qop = "auth"
				break
			}
		}
		if qop == "" {
			return "", fmt.Errorf("unsupported digest qop %q", rawQOP)
		}
	}

	cnonce, err := randomHex()
	if err != nil {
		return "", err
	}
	const nc = "00000001"

	ha1 := md5Hex(username + ":" + realm + ":" + password)
	if strings.EqualFold(algorithm, "MD5-sess") {
		ha1 = md5Hex(ha1 + ":" + nonce + ":" + cnonce)
	}
	ha2 := md5Hex(method + ":" + uri)

	parts := []string{
		fmt.Sprintf(`username="%s"`, escapeQuoted(username)),
		fmt.Sprintf(`realm="%s"`, escapeQuoted(realm)),
		fmt.Sprintf(`nonce="%s"`, escapeQuoted(nonce)),
		fmt.Sprintf(`uri="%s"`, escapeQuoted(uri)),
	}
	var response string
	if qop != "" {
		response = md5Hex(ha1 + ":" + nonce + ":" + nc + ":" + cnonce + ":" + qop + ":" + ha2)
		parts = append(parts,
			"qop="+qop,
			"nc="+nc,
			fmt.Sprintf(`cnonce="%s"`, cnonce),
		)
	} else {
		response = md5Hex(ha1 + ":" + nonce + ":" + ha2)
	}
	parts = append(parts, fmt.Sprintf(`response="%s"`, response))
	if opaque := challenge["opaque"]; opaque != "" {
		parts = append(parts, fmt.Sprintf(`opaque="%s"`, escapeQuoted(opaque)))
	}
	return "Digest " + strings.Join(parts, ", "), nil
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s)) //nolint:gosec // MusicBrainz HTTP Digest auth uses MD5
	return hex.EncodeToString(sum[:])
}

func randomHex() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func escapeQuoted(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}
