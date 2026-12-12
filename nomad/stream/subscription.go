// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package stream

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/infrashift/openronin/acl"
	"github.com/infrashift/openronin/nomad/structs"
)

const (
	// subscriptionStateOpen is the default state of a subscription. An open
	// subscription may receive new events.
	subscriptionStateOpen uint32 = 0

	// subscriptionStateClosed indicates that the subscription was closed, possibly
	// as a result of a change to an ACL token, and will not receive new events.
	// The subscriber must issue a new Subscribe request.
	subscriptionStateClosed uint32 = 1
)

// ErrSubscriptionClosed is a error signalling the subscription has been
// closed. The client should Unsubscribe, then re-Subscribe.
var ErrSubscriptionClosed = errors.New("subscription closed by server, client should resubscribe")
var ErrACLInvalid = errors.New("Provided ACL token is invalid for requested topics")

type Subscription struct {
	// state must be accessed atomically 0 means open, 1 means closed with reload
	state uint32

	req *SubscribeRequest

	// currentItem stores the current buffer item we are on. It
	// is mutated by calls to Next.
	currentItem *bufferItem

	// forceClosed is closed when forceClose is called. It is used by
	// EventBroker to cancel Next().
	forceClosed chan struct{}

	// unsub is a function set by EventBroker that is called to free resources
	// when the subscription is no longer needed.
	// It must be safe to call the function from multiple goroutines and the function
	// must be idempotent.
	unsub func()

	// acl is the ACL of the token of a subscription to all namespaces. When
	// it is not nil, the subscription gives only the events of the namespaces
	// in which the ACL allows read-job. The broker replaces it when the token,
	// its policies or its roles change.
	acl atomic.Pointer[acl.ACL]
}

type SubscribeRequest struct {
	Token     string
	Index     uint64
	Namespace string

	Topics map[structs.Topic][]string

	// StartExactlyAtIndex specifies if a subscription needs to
	// start exactly at the requested Index. If set to false,
	// the closest index in the buffer will be returned if there is not
	// an exact match
	StartExactlyAtIndex bool
}

func newSubscription(req *SubscribeRequest, item *bufferItem, unsub func()) *Subscription {
	return &Subscription{
		forceClosed: make(chan struct{}),
		req:         req,
		currentItem: item,
		unsub:       unsub,
	}
}

func (s *Subscription) Next(ctx context.Context) (structs.Events, error) {
	if atomic.LoadUint32(&s.state) == subscriptionStateClosed {
		return structs.Events{}, ErrSubscriptionClosed
	}

	// semscope: allow(NASA-P10-02) The loop ends when an event matches, the context ends or the broker closes the subscription.
	for {
		next, err := s.currentItem.Next(ctx, s.forceClosed)
		switch {
		case err != nil && atomic.LoadUint32(&s.state) == subscriptionStateClosed:
			return structs.Events{}, ErrSubscriptionClosed
		case err != nil:
			return structs.Events{}, err
		}
		s.currentItem = next

		events := filterNamespaceACL(filter(s.req, next.Events.Events), s.acl.Load())
		if len(events) == 0 {
			continue
		}
		return structs.Events{Index: next.Events.Index, Events: events}, nil
	}
}

func (s *Subscription) NextNoBlock() ([]structs.Event, error) {
	if atomic.LoadUint32(&s.state) == subscriptionStateClosed {
		return nil, ErrSubscriptionClosed
	}

	// semscope: allow(NASA-P10-02) The loop ends at the end of the buffer or at the first event that matches. The buffer is finite.
	for {
		next := s.currentItem.NextNoBlock()
		if next == nil {
			return nil, nil
		}
		s.currentItem = next

		events := filterNamespaceACL(filter(s.req, next.Events.Events), s.acl.Load())
		if len(events) == 0 {
			continue
		}
		return events, nil
	}
}

func (s *Subscription) Unsubscribe() {
	s.unsub()
}

// filter events to only those that match a subscriptions topic/keys/namespace
func filter(req *SubscribeRequest, events []structs.Event) []structs.Event {
	if len(events) == 0 {
		return nil
	}

	allTopicKeys := req.Topics[structs.TopicAll]

	// Return all events if subscribed to all namespaces and all topics
	if req.Namespace == "*" && len(allTopicKeys) == 1 && allTopicKeys[0] == string(structs.TopicAll) {
		return events
	}

	var result []structs.Event

	for _, event := range events {
		if req.Namespace != "*" && event.Namespace != "" && event.Namespace != req.Namespace {
			continue
		}

		// *[*] always matches
		if len(allTopicKeys) == 1 && allTopicKeys[0] == string(structs.TopicAll) {
			result = append(result, event)
			continue
		}

		keys := allTopicKeys

		if topicKeys, ok := req.Topics[event.Topic]; ok {
			keys = append(keys, topicKeys...)
		}

		if len(keys) == 1 && keys[0] == string(structs.TopicAll) {
			result = append(result, event)
			continue
		}

		for _, key := range keys {
			if eventMatchesKey(event, key) {
				result = append(result, event)
				continue
			}
		}
	}

	return result
}

func eventMatchesKey(event structs.Event, key string) bool {
	if event.Key == key {
		return true
	}

	for _, fk := range event.FilterKeys {
		if fk == key {
			return true
		}
	}

	return false
}

// setNamespaceACL keeps the ACL of the token for a subscription to all
// namespaces. A management token, or no ACL, gives all events.
func (s *Subscription) setNamespaceACL(aclObj *acl.ACL) {
	if s.req.Namespace != structs.AllNamespacesSentinel || aclObj == nil || aclObj.IsManagement() {
		s.acl.Store(nil)
		return
	}
	s.acl.Store(aclObj)
}

// recheckACL returns false if the changed ACL of the token no longer allows
// the subscription. Else it keeps the changed ACL for the namespace filter.
func (s *Subscription) recheckACL(aclObj *acl.ACL) bool {
	if !aclAllowsSubscription(aclObj, s.req) {
		return false
	}
	s.setNamespaceACL(aclObj)
	return true
}

// filterNamespaceACL removes the events of the namespaces in which the ACL
// does not allow read-job. A nil ACL keeps all events. An event without a
// namespace stays: the subscribe check covers its topic.
func filterNamespaceACL(events []structs.Event, aclObj *acl.ACL) []structs.Event {
	if aclObj == nil || len(events) == 0 {
		return events
	}
	result := make([]structs.Event, 0, len(events))
	for _, event := range events {
		if event.Namespace != "" && !aclObj.AllowNsOp(event.Namespace, acl.NamespaceCapabilityReadJob) {
			continue
		}
		result = append(result, event)
	}
	return result
}
