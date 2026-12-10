package discordgo

import (
	"net/url"
	"strconv"
)

// ------------------------------------------------------------------------------------------------
// Session-bound OAuth2 REST helpers
// ------------------------------------------------------------------------------------------------

// CurrentApplicationInfo returns the application that owns the session's
// credentials, by calling GET /oauth2/applications/@me. Unlike the CRUD
// helpers in oauth2.go it does not need an application ID and works with
// bot tokens and user tokens alike.
func (s *Session) CurrentApplicationInfo(options ...RequestOption) (st *Application, err error) {
	endpoint := EndpointOAuth2 + "applications/@me"
	body, err := s.RequestWithBucketID("GET", endpoint, nil, endpoint, options...)
	if err != nil {
		return
	}
	err = unmarshal(body, &st)
	return
}

// OAuth2CurrentUser returns the user the given access token belongs to,
// by calling GET /users/@me with the token in the Authorization header.
// Requires the identify scope (and email for the e-mail field).
func (s *Session) OAuth2CurrentUser(accessToken string, options ...RequestOption) (st *User, err error) {
	body, err := s.RequestWithBucketID("GET", EndpointUser("@me"), nil, EndpointUsers,
		append(options, WithBearerToken(accessToken))...)
	if err != nil {
		return
	}
	err = unmarshal(body, &st)
	return
}

// OAuth2CurrentUserGuilds returns the guilds the token's user is in, by
// calling GET /users/@me/guilds with the token. Requires the guilds scope.
func (s *Session) OAuth2CurrentUserGuilds(accessToken string, limit int, beforeID, afterID string, withCounts bool, options ...RequestOption) (st []*UserGuild, err error) {
	uri := EndpointUserGuilds("@me")
	v := urlValuesForOAuth2UserGuilds(limit, beforeID, afterID, withCounts)
	if encoded := v.Encode(); encoded != "" {
		uri += "?" + encoded
	}
	body, err := s.RequestWithBucketID("GET", uri, nil, EndpointUserGuilds(""),
		append(options, WithBearerToken(accessToken))...)
	if err != nil {
		return
	}
	err = unmarshal(body, &st)
	return
}

// urlValuesForOAuth2UserGuilds builds the query parameters of the
// /users/@me/guilds endpoint, mirroring Session.UserGuilds.
func urlValuesForOAuth2UserGuilds(limit int, beforeID, afterID string, withCounts bool) url.Values {
	v := url.Values{}
	if limit > 0 {
		v.Set("limit", strconv.Itoa(limit))
	}
	if beforeID != "" {
		v.Set("before", beforeID)
	}
	if afterID != "" {
		v.Set("after", afterID)
	}
	if withCounts {
		v.Set("with_counts", "true")
	}
	return v
}

// OAuth2CurrentUserConnections returns the third-party connections of the
// token's user, by calling GET /users/@me/connections with the token.
// Requires the connections scope.
func (s *Session) OAuth2CurrentUserConnections(accessToken string, options ...RequestOption) (st []*UserConnection, err error) {
	endpoint := EndpointUserConnections("@me")
	body, err := s.RequestWithBucketID("GET", endpoint, nil, endpoint,
		append(options, WithBearerToken(accessToken))...)
	if err != nil {
		return
	}
	err = unmarshal(body, &st)
	return
}

// OAuth2CurrentUserGuildJoin adds the token's user to the given guild,
// by calling PUT /users/@me/guilds/{guild.id}. Authorization uses the
// session's own token (a bot token) while the user token is passed in the
// request body, exactly as the endpoint requires. Requires the
// guilds.join scope on the user token.
//
//	params may carry a nickname and initial role assignments; it may be
//	nil.
//
// The endpoint answers with the joined Guild.
func (s *Session) OAuth2CurrentUserGuildJoin(accessToken, guildID string, params *GuildMemberAddParams, options ...RequestOption) (st *Guild, err error) {
	if params == nil {
		params = &GuildMemberAddParams{}
	}
	// The body must carry the user's access token, never a stale one.
	params.AccessToken = accessToken
	body, err := s.RequestWithBucketID("PUT", EndpointUserGuild("@me", guildID), params, EndpointUserGuild("", guildID), options...)
	if err != nil {
		return
	}
	err = unmarshal(body, &st)
	return
}

// WithBearerToken overrides the Authorization header of a request with the
// given bearer token. It is the escape hatch used by the OAuth2CurrentUser*
// helpers to authenticate with a user OAuth2 token instead of the session
// token; it can also be used directly.
func WithBearerToken(token string) RequestOption {
	return WithHeader("Authorization", "Bearer "+token)
}
