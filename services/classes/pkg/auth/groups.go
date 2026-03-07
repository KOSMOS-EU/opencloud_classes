package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// GraphMemberOf represents a group membership from Graph API.
type GraphMemberOf struct {
	DisplayName string `json:"displayName"`
	ID          string `json:"id"`
}

// GraphMeResponse represents the /me endpoint response.
type GraphMeResponse struct {
	MemberOf []GraphMemberOf `json:"memberOf"`
}

// CheckGroupMembership checks if a user is a member of a specific group
// by querying the OpenCloud Graph API.
func CheckGroupMembership(ctx context.Context, oidcToken, publicURL, groupName string) (bool, error) {
	if groupName == "" {
		return false, nil
	}

	// Create HTTP client with timeout
	client := &http.Client{
		Timeout: 10 * time.Second,
	}

	// Build request to Graph API
	url := publicURL + "/graph/v1.0/me?$expand=memberOf"
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return false, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+oidcToken)
	req.Header.Set("Accept", "application/json")

	// Make request
	resp, err := client.Do(req)
	if err != nil {
		return false, fmt.Errorf("graph API request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("graph API returned status %d", resp.StatusCode)
	}

	// Parse response
	var meResp GraphMeResponse
	if err := json.NewDecoder(resp.Body).Decode(&meResp); err != nil {
		return false, fmt.Errorf("failed to decode response: %w", err)
	}

	// Check if user is member of the specified group
	for _, group := range meResp.MemberOf {
		if group.DisplayName == groupName {
			return true, nil
		}
	}

	return false, nil
}
