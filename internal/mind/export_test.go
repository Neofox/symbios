package mind

// WatersOf shows the tests what a word for water means to one who goes there.
func WatersOf(k *Known, word string) string { return k.waters(word, DoGo) }
