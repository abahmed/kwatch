package dashboard

import "context"

// signinMethod is a sign-in where kwatch sends the browser to a
// provider and the provider sends it back with a code: OpenID Connect
// or GitHub. One is on at a time.
type signinMethod interface {
	// label is the provider's name on the button.
	label() string
	// method is what a session says it came from.
	method() string
	// paths are the addresses of the flow on this server.
	paths() (login, callback string)
	// begin is where to send the browser for this flow.
	begin(ctx context.Context, flow oidcFlow) (string, error)
	// identify exchanges the code and reads who signed in.
	identify(ctx context.Context, code string, flow oidcFlow) (
		Identity, error)
}

func (o *oidcAuth) label() string  { return o.opts.Name }
func (o *oidcAuth) method() string { return MethodOIDC }
func (o *oidcAuth) paths() (login, callback string) {
	return oidcLoginPath, oidcCallbackPath
}

// callbackPath is where the flow cookie is sent back.
func (a *Auth) callbackPath() string {
	_, callback := a.sso.signin.paths()
	return callback
}
