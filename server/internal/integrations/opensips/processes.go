package opensips

import "context"

// Process describes one OpenSIPS process returned by the core ps command.
type Process struct {
	ID   int    `json:"ID"`
	PID  int    `json:"PID"`
	Type string `json:"Type"`
}

// ProcessList is the result shape returned by the OpenSIPS ps command.
type ProcessList struct {
	Processes []Process `json:"Processes"`
}

// GetProcesses returns the OpenSIPS process table.
func (c *Client) GetProcesses(ctx context.Context) ([]Process, error) {
	var processList ProcessList
	if err := c.Call(ctx, "ps", nil, &processList); err != nil {
		return nil, err
	}
	return processList.Processes, nil
}

// Ping verifies that the MI endpoint can execute the core ps command.
func (c *Client) Ping(ctx context.Context) error {
	processes, err := c.GetProcesses(ctx)
	if err != nil {
		return err
	}
	if processes == nil {
		return ErrInvalidResponse
	}
	return nil
}
