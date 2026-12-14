package paddle

import "net/http"

// VerifyWebhook checks the signature and timestamp before the handler decodes the body.
func (c *Client) VerifyWebhook(r *http.Request) bool {
	if c.verifier == nil {
		return false
	}
	ok, err := c.verifier.Verify(r)
	return err == nil && ok
}
