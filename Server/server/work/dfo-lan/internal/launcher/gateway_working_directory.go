package launcher

import "path/filepath"

// gatewayWorkingDirectory is shared by the command plan and the process launch.
func gatewayWorkingDirectory(module string, archive InnerPVFStatus) string {
	if archive.DirectClient {
		return module
	}
	return filepath.Dir(filepath.Dir(module))
}
