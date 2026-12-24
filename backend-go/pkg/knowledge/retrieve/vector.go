package retrieve

import "github.com/pgvector/pgvector-go"

// toVector 把 float32 切片转为 pgvector 向量。
func toVector(v []float32) pgvector.Vector {
	return pgvector.NewVector(v)
}
