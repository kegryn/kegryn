package rustfs

import (
    "context"
    "fmt"
    "net/http"
)

func (c *Client) EnsureBucket(ctx context.Context) error {
	request, err := c.newRequest(ctx, http.MethodHead, "", nil, emptySHA256, "")
	if err != nil {
		return err
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("check RustFS bucket: %w", err)
	}
	_ = response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return nil
	}
	if response.StatusCode != http.StatusNotFound {
		return fmt.Errorf("check RustFS bucket returned %s", response.Status)
	}

	request, err = c.newRequest(ctx, http.MethodPut, "", nil, emptySHA256, "")
	if err != nil {
		return err
	}
	response, err = c.http.Do(request)
	if err != nil {
		return fmt.Errorf("create RustFS bucket: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK || response.StatusCode == http.StatusCreated ||
		response.StatusCode == http.StatusConflict {
		return nil
	}
	return responseError("create RustFS bucket", response)
}

