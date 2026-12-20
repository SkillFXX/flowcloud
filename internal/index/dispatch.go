package index

import (
	"context"
	"log"
	"maps"
	"slices"
	"time"
)

// dispatch mène de front jusqu'à « limit » tâches d'une même file. next choisit la suivante hors
// de celles en cours ; il renvoie false quand il n'y en a plus.
func dispatch[K comparable](ctx context.Context, name string, limit func() (int, error),
	next func(busy []K) (K, bool, error), work func(K) error) {
	busy := map[K]bool{}
	done := make(chan K)
	for {
		n, err := limit()
		for err == nil && len(busy) < n {
			var key K
			var found bool
			if key, found, err = next(slices.Collect(maps.Keys(busy))); !found {
				break
			}
			busy[key] = true
			go func() {
				if err := work(key); err != nil && ctx.Err() == nil {
					log.Print(name, " : ", err)
					select { // ne pas reprendre aussitôt un élément qui échoue
					case <-ctx.Done():
					case <-time.After(30 * time.Second):
					}
				}
				select {
				case done <- key:
				case <-ctx.Done():
				}
			}()
		}
		if err != nil && ctx.Err() == nil {
			log.Print(name, " : ", err)
		}
		select {
		case <-ctx.Done():
			return
		case key := <-done:
			delete(busy, key)
		case <-time.After(2 * time.Second):
		}
	}
}
