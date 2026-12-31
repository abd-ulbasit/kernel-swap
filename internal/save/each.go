package save

import (
	"errors"
	"fmt"
	"sync"
)

// Each runs do on every item, limit at a time. After a failure it starts no more, waits for those
// that run, and returns all the errors. A panic becomes an error: in a goroutine it would end the
// program, and nobody could put the node right.
func Each[T any](limit int, items []T, do func(T) error) error {
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		errs []error
	)
	free := make(chan struct{}, max(limit, 1))
	for _, item := range items {
		free <- struct{}{}
		mu.Lock()
		failed := len(errs) > 0
		mu.Unlock()
		if failed {
			break
		}
		wg.Go(func() {
			defer func() { <-free }()
			if err := safely(func() error { return do(item) }); err != nil {
				mu.Lock()
				defer mu.Unlock()
				errs = append(errs, err)
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func safely(do func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("panic: %v", v)
		}
	}()
	return do()
}
