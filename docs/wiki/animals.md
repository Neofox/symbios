# Sheep, rabbits, hens and a dog

<p class="lede">The creature is not alone. A flock of five sheep grazes on the meadow west of its cottage, six rabbits live by the terraces and beyond the pond, and four hens scratch about beside the cottage. They follow the sun, notice the creature, and mind their own business. And one morning a dog stands on the beach.</p>

<figure><img src="../superpowers/evidence/2026-12-23-animals/flock.jpg" alt="Sheep with dark faces graze on a stepped green meadow between trees." loading="lazy" /><figcaption>The flock on the west meadow, a few minutes' walk from the cottage door.</figcaption></figure>

## Two clocks

An animal is awake while the sun stands between two heights.

| | Awake | By day | At night |
| --- | --- | --- | --- |
| Sheep | From just before sunrise until just after sunset | Grazes and wanders | Sleeps |
| Rabbit | Around sunrise and sunset, while the sun is between 9° below and 14° above the horizon | Rests | Sleeps |

Awake, an animal grazes for a while, then walks to another place near its home, or grazes again. It walks by the creature's own rule: at most one block up or down at a time. It stays on dry ground under the open sky and keeps out of houses, water and other animals' way.

## Meeting the creature

- **A rabbit runs.** It stops and looks when the creature walks within 9 m. Within 6 m it is off, at twice the creature's speed.
- **A sheep stays.** It turns its head to a creature that walks by within 4 m, and steps aside only when the creature is about to walk into it.

An animal never stands in the creature's way: the creature can walk through it. Only a new block cannot be put where an animal stands.

<figure><img src="../superpowers/evidence/2026-12-23-animals/rabbit.jpg" alt="A brown rabbit with long ears sits beside pink flowers near the pond." loading="lazy" /><figcaption>A rabbit at rest by the pond, with the last snow of a cold spring night.</figcaption></figure>

## Wool

A sheep carries up to three pieces of [wool](/materials). With a [knife](/recipes#knife) in its pack the creature takes one at a time with `gather`, and the sheep stands still for it. You can see how much is left: a full fleece, a thin one, or a bare sheep. One piece grows back in about 16 hours of world time.

A [loom](/recipes#loom) spins one piece of wool into [two threads](/recipes#yarn), so the creature can make cloth, a bag or a bed without growing flax first.

Pressed by hand, a piece of wool becomes a block of [felt](/materials#felt), soft and quick to take up again. With [dye](/recipes#dye) at the workbench it turns [blue](/materials#dyed-felt): a wall hanging you can build, or a rug.

## Hens and eggs

Four hens live just west of the cottage. They stay up from sunrise to sunset, scratch and peck, and let the creature come close before they flutter off. Now and then one of them leaves an [egg](/recipes#fried-egg) in the grass, until four lie about. The creature picks them up. Over a fire an egg becomes a [fried egg](/recipes#fried-egg), an [omelette](/recipes#omelette) or a [cake](/recipes#cake).

## The dog

It comes ashore by itself, on a morning, where nobody is. It is wild at first. It is the one animal that remembers something: how it was treated.

| | How close it comes | What it does |
| --- | --- | --- |
| It keeps its distance | 11 to 17 m | Watches, comes along from afar, and runs when the creature walks up to it. It eats what is thrown to it once nobody stands beside the food. |
| It is used to the creature | 5 to 9 m | Comes now and then when it is called, lets itself be stroked, and runs after a stick. |
| A friend | right beside it | Follows, lies down where the creature rests, sleeps beside its bed, and brings it a stick, a shell or a feather now and then. |

Food helps most, then being stroked, playing, and simply sitting still near it. Being chased sets it back a little, though never to the beginning. It took a very patient creature in a test about four hours. It breaks nothing, hunts nothing and needs nothing, and nothing happens to it.

The creature deals with it by [`handle_animal`](/actions): it calls, feeds, strokes, throws something, or gives it a name. No language model is asked for the dog.

## What animals leave alone

They look as if they eat, but no grass is lost. They trample nothing and drink nothing, and a growing tree makes them move. The island with animals and the island without them ran side by side for ten days, and everything else, down to each drop of soil water and each seed, stayed the same.

Their number is fixed. No animal is born, dies or is hunted yet. Those need food, breeding and death in balance, which is a plan of its own.

[ADR 0027](/source/docs/adr/0027-animals.md.txt) has the rules, [ADR 0035](/source/docs/adr/0035-a-dog-and-a-stove.md.txt) those of the dog and [ADR 0036](/source/docs/adr/0036-things-that-want-looking-after.md.txt) those of the hens.

<!-- sources:worlds/island/manifest.json worlds/island/entities.json internal/world/animals.go internal/world/tame.go internal/world/animals_test.go -->
