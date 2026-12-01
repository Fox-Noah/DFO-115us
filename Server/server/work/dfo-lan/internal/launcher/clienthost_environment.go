package launcher

import (
	"fmt"
	"path/filepath"
	"strings"

	"dfolan/internal/adventureelite"
)

// The direct --host-client entry retains its positional arguments and process
// lifecycle, but shares the normal launch's caller-owned mod configuration.
func bindClientHostEnvironment(options ClientHostOptions, executable string) (ClientHostOptions, error) {
	base := options.Env
	if base == nil {
		base = CurrentEnv()
	}
	env := newChildEnv(BuildServerEnv(base, nil, false))
	route, err := planClientLaunch(env)
	if err != nil {
		return options, err
	}
	if route.Wrapper.Enabled() {
		options.Wrapper, options.WrapperDLL = route.Wrapper.Host, route.Wrapper.DLL
	}
	if _, err := resolveWrapperTargets(options.Wrapper, options.WrapperDLL); err != nil {
		return options, err
	}
	if adventureelite.EnabledValue(env.Get(adventureelite.EnvKey)) {
		root, err := clientHostPackageRoot(executable)
		if err != nil {
			return options, err
		}
		options.AdventureEliteDLL, err = adventureEliteDLL(root, env)
		if err != nil {
			return options, err
		}
	}
	options.Env = env.List()
	return options, nil
}

// dfolauncher is deployed at <Server>/server/work/dfo-lan/bin. Derive the
// package containing its plugins from that executable, never from cwd or
// a remembered developer checkout.
func clientHostPackageRoot(executable string) (string, error) {
	bin := filepath.Dir(executable)
	module := filepath.Dir(bin)
	work := filepath.Dir(module)
	server := filepath.Dir(work)
	if !strings.EqualFold(filepath.Base(bin), "bin") ||
		!strings.EqualFold(filepath.Base(module), "dfo-lan") ||
		!strings.EqualFold(filepath.Base(work), "work") ||
		!strings.EqualFold(filepath.Base(server), "server") {
		return "", fmt.Errorf("client host executable must be deployed at <Server>/server/work/dfo-lan/bin: %s", executable)
	}
	return filepath.Dir(server), nil
}
