# clockpoll

The `clockpoll` analyzer, bound through the same typed adapter, reports in `_test.go` files a `for`
loop whose condition calls `time.Now`, `time.Since` or `time.Until`, and a loop without an
initializer or post statement that selects on `time.After`, directly or through a variable set
from it. It reports each loop once.
