package storage

import "testing"

func TestValidateObjectKey(t *testing.T) {
	for _, key := range []string{
		"avatars/user-1/image.jpg",
		"posts/user-1/post-1/image.webp",
	} {
		if err := validateObjectKey(key); err != nil {
			t.Errorf("expected valid key %q: %v", key, err)
		}
	}

	for _, key := range []string{
		"../outside.jpg",
		"/absolute/image.png",
		"avatars/user/image.svg",
		"avatars\\user\\image.jpg",
	} {
		if err := validateObjectKey(key); err == nil {
			t.Errorf("expected invalid key %q to be rejected", key)
		}
	}
}
