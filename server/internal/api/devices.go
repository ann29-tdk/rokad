package api

import (
	"slices"

	"rokad/internal/store"
)

const unnamed = "An older sign-in"

type devicesOut struct {
	Devices []store.Session `json:"devices"`
}

func listDevices(s *Server, c *call, _ none) (devicesOut, error) {
	devices, err := s.store.Sessions(c.r.Context(), c.user.ID, c.digest)
	for i := range devices {
		if devices[i].Device == "" {
			devices[i].Device = unnamed
		}
	}
	slices.SortStableFunc(devices, func(a, b store.Session) int {
		switch {
		case a.Here == b.Here:
			return 0
		case a.Here:
			return -1
		}
		return 1
	})
	return devicesOut{devices}, err
}

func endDevice(s *Server, c *call, in idPath) (none, error) {
	ended, err := s.store.EndDevice(c.r.Context(), c.user.ID, in.ID, c.digest, s.farewell(c, c.user))
	if err == nil && ended.Here {
		s.setCookie(c, "", 0)
	}
	return none{}, err
}

func signOut(s *Server, c *call, _ none) (none, error) {
	s.setCookie(c, "", 0)
	return none{}, s.store.EndSession(c.r.Context(), c.digest, s.farewell(c, c.user)([]store.Session{{Device: c.device, Place: c.place, Here: true}})...)
}

func signOutOthers(s *Server, c *call, _ none) (none, error) {
	return none{}, s.store.EndOtherSessions(c.r.Context(), c.user.ID, c.digest, s.farewell(c, c.user))
}
