package gamedata

func (s *Source) OfflineChannelTowns() ([]uint32, error) {
	catalogs := &Catalogs{}
	if err := preparePVFChannels(catalogs, s); err != nil {
		return nil, err
	}
	towns := make([]uint32, 0, len(catalogs.ChannelTowns))
	for _, town := range catalogs.ChannelTowns {
		towns = append(towns, town.TownID)
	}
	return towns, nil
}
