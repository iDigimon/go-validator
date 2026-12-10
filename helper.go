package validator

type PosArray[T IPos] []T

func (p PosArray[T]) Len() int {
	return len(p)
}

func (p PosArray[T]) Less(i, j int) bool {
	return p[i].Pos() < p[j].Pos()
}

func (p PosArray[T]) Swap(i, j int) {
	p[i], p[j] = p[j], p[i]
}
