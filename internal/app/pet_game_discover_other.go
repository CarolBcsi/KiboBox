//go:build !windows

package app

func discoverPetGameClientsOS() map[petGameRegion]string {
	return map[petGameRegion]string{}
}
