package clover

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nyaruka/clover/v26/models"
)

// handles an interchange request
func handleInterchange(s *Server, w http.ResponseWriter, r *http.Request) error {
	interchangeUUID := chi.URLParam(r, "interchangeUUID")

	// look up our interchange
	interchange, err := models.GetInterchange(r.Context(), s.rt.DB, interchangeUUID)
	if err != nil {
		return err
	}

	if interchange == nil {
		return writeErrorResponse(r.Context(), w, http.StatusNotFound, "interchange not found", fmt.Errorf("interchange not found"))
	}

	// keep the raw body so we forward it as received, whatever its content type
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		return err
	}
	if len(body) > maxBodyBytes {
		return writeErrorResponse(r.Context(), w, http.StatusRequestEntityTooLarge, "request body too large", fmt.Errorf("request body exceeds %d bytes", maxBodyBytes))
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	// get our URN from our incoming message
	err = r.ParseForm()
	if err != nil {
		return err
	}

	sender := r.Form.Get("sender")
	if sender == "" {
		return writeErrorResponse(r.Context(), w, http.StatusBadRequest, "missing sender field", fmt.Errorf("missing sender field"))
	}
	urn := interchange.Scheme + ":+" + strings.TrimLeft(sender, "+")

	// the channel we will route to
	var routedChannel *models.Channel
	var routingReason string

	// get our text
	message := r.Form.Get("message")

	// see if our text is any of our keywords, if so, assign this URN to that channel
	message = strings.ToLower(strings.TrimSpace(message))
	for _, channel := range interchange.Channels {
		for _, keyword := range channel.Keywords {
			if message == keyword {
				routedChannel = &channel
				routingReason = fmt.Sprintf("keyword '%s'", keyword)
				break
			}
		}

		// we found a matching channel, associate this URN
		if routedChannel != nil {
			err := models.SetChannelForURN(r.Context(), s.rt.DB, interchange, routedChannel, urn)
			if err != nil {
				return err
			}
			break
		}
	}

	// if not, look up current mapping for this URN
	if routedChannel == nil {
		routedChannel, err = models.GetChannelForURN(r.Context(), s.rt.DB, interchange, urn)
		if err != nil {
			return err
		}

		if routedChannel != nil {
			routingReason = "urn mapping"
		}
	}

	// didn't find any explicit routes, use our default chanel
	if routedChannel == nil {
		routedChannel = &interchange.Channels[0]
		routingReason = "default channel"
	}

	slog.Info("forwarding request",
		"interchange_uuid", interchange.UUID,
		"channel_uuid", routedChannel.UUID,
		"base_url", routedChannel.URL,
		"urn", urn,
		"message", message,
		"routing_reason", routingReason,
	)

	return forwardRequest(r.Context(), w, r, body, routedChannel)
}

func forwardRequest(ctx context.Context, w http.ResponseWriter, r *http.Request, body []byte, channel *models.Channel) error {
	// parse our channel URL
	queryPart := ""
	if r.URL.RawQuery != "" {
		queryPart = "?" + r.URL.RawQuery
	}
	outURL, err := url.Parse(channel.URL + queryPart)
	if err != nil {
		return err
	}

	// create our new outbound request
	outRequest, err := http.NewRequestWithContext(ctx, r.Method, outURL.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}

	copyHeaders(outRequest.Header, r.Header)

	// leave compression to our transport, which decompresses responses for us - a client's own Accept-Encoding
	// would stop it doing so and we'd pass on a compressed body without its Content-Encoding
	outRequest.Header.Del("Accept-Encoding")

	log := slog.With(
		"channel_uuid", channel.UUID,
		"url", outURL,
		"method", outRequest.Method,
	)

	if r.Method == http.MethodPost {
		log = log.With("form", r.PostForm)
	}

	// fire it off
	resp, err := client.Do(outRequest)
	if err != nil {
		log.Error("error fowarding request", "error", err)
		return err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	log.Info("request forwarded", "status_code", resp.StatusCode)

	// we respond in the same way our downstream server did, though the body may since have been decompressed
	copyHeaders(w.Header(), resp.Header)
	w.Header().Del("Content-Length")
	w.Header().Del("Content-Encoding")
	w.WriteHeader(resp.StatusCode)
	_, err = w.Write(respBody)

	return err
}

// hopHeaders are the hop-by-hop headers, which apply to a single connection and so aren't forwarded
var hopHeaders = []string{
	"Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Proxy-Connection", "Te", "Trailer",
	"Transfer-Encoding", "Upgrade",
}

// copyHeaders copies the end-to-end headers in src to dst
func copyHeaders(dst, src http.Header) {
	skip := make(map[string]bool, len(hopHeaders))
	for _, h := range hopHeaders {
		skip[h] = true
	}
	for _, v := range src.Values("Connection") {
		for h := range strings.SplitSeq(v, ",") {
			skip[http.CanonicalHeaderKey(strings.TrimSpace(h))] = true
		}
	}

	for k, vs := range src {
		if !skip[k] {
			dst[k] = append([]string(nil), vs...)
		}
	}
}

// maxBodyBytes matches the limit http.Request.ParseForm applies to form bodies
const maxBodyBytes = 10 << 20

var client *http.Client

func init() {
	tr := &http.Transport{
		MaxIdleConns:    10,
		IdleConnTimeout: 30 * time.Second,
	}
	client = &http.Client{Transport: tr}
}
