package learners

// The words of assigned nicknames (FR-LRN-06, D29): harmless, kind or
// neutral, and safe in any pair. An adjective and an animal together are at
// most 16 characters, so a suffix of up to 4 digits fits in 20 (D146); a
// test checks it. Left out on purpose: animals used as insults (e.g. pig,
// rat, snake), and words with a rude second meaning.

var adjectives = []string{
	"Amber", "Blue", "Bold", "Brave", "Breezy", "Bright", "Calm", "Cheery",
	"Clever", "Coral", "Cosmic", "Curious", "Dreamy", "Eager", "Epic", "Fluffy",
	"Frosty", "Funny", "Gentle", "Golden", "Grand", "Green", "Happy", "Jade",
	"Jolly", "Kind", "Lively", "Lucky", "Lunar", "Magic", "Mellow", "Merry",
	"Mighty", "Misty", "Nimble", "Noble", "Orange", "Peppy", "Pink", "Plucky",
	"Polite", "Purple", "Quick", "Quiet", "Rapid", "Red", "Royal", "Ruby",
	"Shiny", "Silky", "Silver", "Sleepy", "Smart", "Snowy", "Sparky", "Speedy",
	"Starry", "Steady", "Sunny", "Super", "Swift", "Tidy", "Velvet", "Wise",
	"Witty", "Zesty", "Zippy",
}

var animals = []string{
	"Alpaca", "Badger", "Bear", "Beetle", "Bison", "Butterfly", "Camel", "Cheetah",
	"Chipmunk", "Crane", "Deer", "Dolphin", "Dragonfly", "Eagle", "Falcon", "Fawn",
	"Firefly", "Fox", "Gazelle", "Gecko", "Giraffe", "Hamster", "Hedgehog", "Heron",
	"Ibex", "Jaguar", "Kangaroo", "Kitten", "Koala", "Lamb", "Lemur", "Leopard",
	"Lion", "Llama", "Lynx", "Manatee", "Meerkat", "Moose", "Narwhal", "Octopus",
	"Orca", "Otter", "Owl", "Panda", "Panther", "Parrot", "Pelican", "Penguin",
	"Pony", "Puffin", "Puma", "Rabbit", "Raccoon", "Robin", "Salmon", "Seahorse",
	"Seal", "Sparrow", "Squirrel", "Starfish", "Swan", "Tiger", "Toucan", "Turtle",
	"Walrus", "Whale", "Wolf", "Wombat", "Yak", "Zebra",
}
