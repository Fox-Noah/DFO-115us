package main

import "fmt"

// Death state belongs to the RunID, so moving rooms retains its spent quota.
func (w *worldSession) checkSourceCoinLimit() error {
	limit := w.activeDungeon.Definition.CoinLimit
	if limit > 0 {
		bonus, err := w.highestWornAffix("coin_limit", 1, 5)
		if err != nil {
			return err
		}
		limit += bonus
	}
	if limit > 0 && w.pilotDeath.CoinsUsed >= limit {
		return fmt.Errorf("dungeon revive limit reached: %d/%d", w.pilotDeath.CoinsUsed, limit)
	}
	return nil
}
