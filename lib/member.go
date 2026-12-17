package lib

import (
	"context"
	"fmt"
)

// ListMembers retrieves the household members with access to a frame, with
// each member's email resolved from the included user records.
func (c *Client) ListMembers(ctx context.Context, frameID string) ([]Member, error) {
	req, err := newRequest(ctx, "GET", c.membersURL(frameID))
	if err != nil {
		return nil, fmt.Errorf("failed to create list members request: %w", err)
	}

	var apiResp memberAPIResponse
	if err := c.get(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to list members: %w", err)
	}

	emails := includedUserEmails(apiResp.Included)
	members := make([]Member, len(apiResp.Data))
	for i := range apiResp.Data {
		members[i] = apiResp.Data[i].toMember(emails)
	}
	return members, nil
}

// InviteMember gives the account with email access to a frame. It returns
// the new member, or nil when the API answers without one.
func (c *Client) InviteMember(ctx context.Context, frameID, email string) (*Member, error) {
	body := map[string]string{"email": email}
	req, err := newRequestWithBody(ctx, "POST", c.membersURL(frameID), body)
	if err != nil {
		return nil, fmt.Errorf("failed to create invite member request: %w", err)
	}

	var apiResp memberAPISingleResponse
	if err := c.post(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to invite member: %w", err)
	}
	return apiResp.member(), nil
}

// SetMemberRole changes a member's role (MemberRoleMember or
// MemberRoleSenderOnly). memberID is the member's user ID (Member.ID), not
// the MembershipID. It returns the updated member, or nil when the API
// answers without one.
func (c *Client) SetMemberRole(ctx context.Context, frameID, memberID, role string) (*Member, error) {
	body := map[string]string{"role": role}
	req, err := newRequestWithBody(ctx, "PATCH", c.memberURL(frameID, memberID), body)
	if err != nil {
		return nil, fmt.Errorf("failed to create set member role request: %w", err)
	}

	var apiResp memberAPISingleResponse
	if err := c.patch(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to set member role: %w", err)
	}
	return apiResp.member(), nil
}

// BlockMember removes a member's access to a frame. memberID is the
// member's user ID (Member.ID). The Skylight app calls this blocking:
// ApproveMember restores access.
func (c *Client) BlockMember(ctx context.Context, frameID, memberID string) error {
	req, err := newRequest(ctx, "DELETE", c.memberURL(frameID, memberID))
	if err != nil {
		return fmt.Errorf("failed to create block member request: %w", err)
	}

	if err := c.doDelete(req); err != nil {
		return fmt.Errorf("failed to block member: %w", err)
	}
	return nil
}

// ApproveMember approves a pending access request or unblocks a blocked
// member. memberID is the member's user ID (Member.ID). It returns the
// member, or nil when the API answers without one.
func (c *Client) ApproveMember(ctx context.Context, frameID, memberID string) (*Member, error) {
	req, err := newRequest(ctx, "POST", c.memberURL(frameID, memberID)+"/approve")
	if err != nil {
		return nil, fmt.Errorf("failed to create approve member request: %w", err)
	}

	var apiResp memberAPISingleResponse
	if err := c.post(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to approve member: %w", err)
	}
	return apiResp.member(), nil
}

func (c *Client) membersURL(frameID string) string {
	return fmt.Sprintf("%s/frames/%s/users", c.effectiveURL(), pathSeg(frameID))
}

// memberURL is the route for one member, keyed by user ID.
func (c *Client) memberURL(frameID, memberID string) string {
	return c.membersURL(frameID) + "/" + pathSeg(memberID)
}

// member flattens the response, or returns nil when it has no data.
func (r *memberAPISingleResponse) member() *Member {
	if r.Data == nil {
		return nil
	}
	m := r.Data.toMember(includedUserEmails(r.Included))
	return &m
}
