package cache

import "lgo-cache/cache/cachepb"

type PeerPicker interface {
	PickPeer(key string) (peer PeerGetter, ok bool)
}

type PeerGetter interface {
	Get(Req *cachepb.Request) (*cachepb.Response, error)
}
