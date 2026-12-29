# go-facts-proven-purity

A Go analysis library that judges, from the code, whether each function is
**proven-purity-preserving**, as [code-rulebook](https://github.com/ianflanagan1/code-rulebook)'s
vocabulary defines it, and when it isn't, says which items of the definition
it fails and what fails each. It reports nothing itself.

A function is proven-purity-preserving exactly when:

1. **mutable-ambient-read**: no code it can reach reads an ambient effect
   (the clock, a file, an environment variable, global state…), and no
   package-level variable that code reads, outside the standard library, is
   filled while its package loads by an ambient operation or by foreign code;
2. **ambient-write**: no code it can reach writes one;
3. each parameter, its receiver among them, is
   (a) **argument-changing**-free: no code it can reach changes what the
   parameter is bound to, and
   (b) **identity-reading**-free: no code it can reach compares it by identity;
4. **within-run-platform-variance**: no code it can reach holds an operation
   whose result can differ within one run, such as a floating-point
   multiply-add the compiler fuses at some call-sites;
5. **foreign-code**: no code it can reach is written in another language.

What code can reach is its body, every function literal in it, every
function it calls or takes as a value, and every method that a value it puts
in an interface lets other code run. Operations of the standard library and the syntax are judged by
code-rulebook's Go operation-catalog rather than their bodies. Calls through
a function value or an interface value the function was passed are its
caller's code; other calls the code doesn't settle fail items 1, 2 and 4.

Only code reached through a parameter, field or element declared as an
interface, a func or a type parameter is the caller's. A method of a type
the code declares a value as is the function's own code wherever the value
goes, and so is a function the code names or writes, wherever it is passed:

- A value of a concrete type, a parameter among them, that reaches a call
  which runs code on it, such as `sort.Sort`, `fmt.Sprint` or a callee's
  code-running parameter, runs every method of that type and of each type it
  holds, on itself, other than those that no such code can call (below). So
  does a value converted to an interface or a type parameter, or a copy of
  one, such as a string-based `Host` read from a parameter.
- A call of an interface's method, such as `w.Write(b)`, runs only the
  methods of that name.
- A declared function, a method value or expression, or a function literal
  that reaches such a call can be run with any of the call's operands.
- A method value, such as `t.Inc`, is judged as a function literal there
  that calls the method on `t`, since whoever the code gives it to can: a
  function that returns one whose method changes `t` fails argument-changing
  on `t`, and one bound to an interface value runs its caller's code.
- A value that the code puts in an interface brings what its type's methods
  reach, as [the next section](#who-answers-for-a-values-methods) says. One
  that the code only makes, holds or hands over as its own type doesn't.
- A value the code builds, by a literal, a declaration, `new`, `make` or a
  conversion, carries what its type's methods do to what it holds, those it
  has from an interface it embeds among them, which run what it holds there:
  the function is charged with what they do to the value as their receiver,
  whatever the code ever stores in it, but not with what they do through
  their other parameters, which whoever calls them passes. Code that runs
  them is charged with that where it runs them:
  `s.Set(t)` runs the `Set` of each type that the code can have put in `s`,
  by a literal, a constant, a zero value or anything else. Where what it
  runs can be a value that a function it calls built, of a type the check
  can't tell, it fails as code that may change and compare by identity what
  it passes. An unexported method of another package isn't charged
  there, since only that package's code can call it.
- A function that stores something in a value answers for what the methods
  of the value's type do to what it stores, as `C{t}` does, whoever built
  the value and by whatever name and type the function reaches it: so does
  `c.P = t`, after `c := newC()` or where `c` is the function's own copy of
  what its caller passed. A value that a call gave can be, or hold, one of
  a type the check can't tell, where its type is or reaches an interface or
  a type parameter: then the function fails as one that may change what it
  stores.
- A call of a method through a value of a type parameter runs code its
  caller supplies, as an interface method call does. So does a call of a
  method that a struct has from an interface it embeds, and a call that
  names an interface's method by its type, as `io.Writer.Write(w, b)` does,
  there or after storing `io.Writer.Write`. An interface value that a
  parameter holds in itself, not through a pointer, holds only what the
  caller passed where the function never assigns the parameter or takes its
  address; otherwise it can also hold anything the parameter reaches.
- A method of the type that a type parameter stands for is the caller's only
  where the constraint names it, or that of another type parameter which
  stands for a pointer to it, or a parameter gives the value. On a value
  that the function made, such as a zero value, `any(s).(Setter).Set(t)` runs
  the function's own code, which the check can't tell, so the function
  fails items 1, 2 and 4 and as one that may change and compare by identity
  what it passes:

  ```go
  func viaAny[S any](t *T) { var s S; any(s).(Setter).Set(t) } // fails
  func passed[S any](s S, t *T) { any(s).(Setter).Set(t) }     // runs its caller's code
  ```

  It passes where the constraint allows only types with no methods, as
  `int | string` does. A function literal's parameter counts as a value that
  the function made, since the check doesn't tell who calls the literal.
- A call of a generic function runs the methods of each type argument that
  its constraint names. It runs every method where nothing the call passes
  for a code-running parameter shows the type, as `index[Plain](nil, t)`
  doesn't, and where a method that it names runs code of the value it is
  called on.

- What a func value or a method gives back is code too. Where a function runs
  code of what its caller's code gives it, as `f().(Setter).Set(t)` does, its
  verdict names the parameter (`Verdict.ResultRunningParameters`), and a
  caller that passes code to one answers for what that code gives:

  ```go
  func run(f func() any, t *T)  { f().(Setter).Set(t) }    // runs its caller's code
  func keep(f func() any) any   { return f() }             // so does this, but none of what f gives
  func makePlain() any          { return Plain{1} }        // (Plain).Set changes t
  func parse() (int, error)     { return 0, errors.New("empty") }

  func Runs(t *T)     { run(makePlain, t) }                // fails: it changes t
  func Keeps(t *T)    { keep(makePlain) }                  // proven
  ```

  What a function literal gives, the analyzer traces. Of what a declared
  function or a method gives, a verdict says only whether it can carry code
  that does something to what it is passed (`Verdict.Gives`, `GivesActingCode`): an
  error from `parse` can't, since its one method takes nothing. What the
  function was passed and gives back doesn't count, since that is judged
  where it is passed, so an `Unwrap` method that returns a field brings
  nothing. The catalog doesn't say either of an operation, so both come from
  its body, and one with no Go body to read is taken to do everything. `fmt`
  is the exception, because the analyzer can't see from its bodies that the
  methods it runs on a value give it text, or an error that it returns, and
  that it runs nothing of what they give.

  A package-level variable of an interface type, such as `io.EOF`, holds
  what its declaration gives it, where no code of its package assigns it
  again or takes its address. So a function that returns `io.EOF` gives
  nothing that acts. Of any other such variable, the analyzer assumes
  that what it holds can do anything.

### Who answers for a value's methods

The function that puts a value in an interface answers for what the methods
of its type reach, whoever made the value and however:

```go
func Zero() (t time.Time)          { return }                  // proven
func Parse() (time.Time, error)    { return time.Time{}, err } // proven
func Read(v any) (time.Time, bool) { t, ok := v.(time.Time); return t, ok } // proven

func Year(t time.Time) int { return t.Year() } // fails: it names the method
func Box(t time.Time) any  { return t }        // fails: it puts t in an interface
func Print() string        { return show(Zero()) } // fails, where show takes an any
```

A variable of type `time.Time` holds a `time.Time` and nothing else, so a
call of a method through it names the method, and the code that makes the
call fails by itself. Code that doesn't name the type can run a method of it
only through an interface, as `v.(interface{ Local() time.Time }).Local()`
does, and that code is its caller's. So somebody has to answer where the
value goes into the interface, and that is the code which puts it there: by
passing, returning, assigning, sending or storing it as one, or by a
conversion. Comparing a value with an interface, or looking it up in a map
whose keys are interfaces, calls no method of it, so that isn't charged.

The function answers for the methods of each type that the value is or
holds, and of each that their functions and exported methods take or give
back, since reflection can call one and get the result in an interface.

A generic function's code is one for every type argument, so its verdict
names the type parameters whose values it puts in an interface
(`Verdict.ConvertedTypeParameters`), and whoever gives the type argument
answers:

```go
func as[T any](v any) (T, bool) { t, ok := v.(T); return t, ok }
func box[T any](v T) any        { return v } // converts T

func Time(v any) (time.Time, bool) { return as[time.Time](v) } // proven
func Boxed(t time.Time) any        { return box(t) }           // fails
```

Where the generic function puts none in an interface, its caller answers only
for the methods that the type parameter's constraint names, which it can
call, and for what it passes to a parameter that the function runs code
through. An operation that the catalog records is taken to convert every type
parameter it has, since an entry doesn't say, so `slices.Clone` of a
`[]time.Time` fails.

### What code that runs on a value can't call

Code that runs on a value can't call every method of every type it holds,
so two kinds aren't charged where it runs:

- **An unexported method of another package**, unless that package's code
  calls, or takes as a value, a method of that name of an interface or a type
  parameter's constraint. Only that package can call the method. A call that
  names it by its type is judged where it is made, so only a call through an
  interface or a type parameter could run it from a value of a type the
  caller can't see. Which function makes that call doesn't matter: where the
  package has one anywhere, the method is charged wherever code runs on the
  value. So `(reflect.Value).call` isn't charged, since `reflect` calls no
  interface's `call`.
- **A method of a type of an internal package of the standard library that
  the value holds only in an unexported field**, as a `reflect.Value` holds
  an `*internal/abi.Type`. Code that doesn't name the method can call it only
  after some code takes the held value out and converts it to an interface or
  a type parameter. The function that converts it is charged instead, with
  what each method the type has does to the value, and so are the functions
  that reach that one:

  ```go
  type Box struct{ gear *gear.Gear } // of a package of the standard library

  func (b Box) Teeth() int { return b.gear.Teeth } // charged with nothing
  func (b Box) Inner() any { return b.gear }       // charged with Gear's methods
  ```

  Here the analyzer takes a value to be converted unless the syntax shows that
  it isn't, and takes every argument of a generic function, of a method of a
  generic type, of an interface's method or of a func value to be. A type with
  a method that does something to, or runs code through, a parameter other
  than its receiver is charged where code runs on the value all the same,
  since only the code there passes that parameter. An embedded field is never
  one that hides what it holds, since reflection reads through it.

The failures of all the methods a value's type gives one call-site stand
as one failure for each item, the one that sorts first.

### What loading a package runs

What runs while a package loads is the package's, not its functions'. A
function answers only for the package-level variables its code names:

```go
var home = os.Getenv("HOME")
var pool = sync.Pool{New: func() any { return new(int) }}

func Home() string         { return home }  // fails mutable-ambient-read
func Pool() *sync.Pool     { return &pool } // fails: its caller can change pool
func Add(a, b int) int     { return a + b } // proven
```

It fails what the code that fills the variable fails, such as by putting a
value in an interface. The code that fills a variable is every initializer
and `init` function that names it, or that names another variable such code
names, directly or in a function of the package that it reaches. So a proven function says nothing of what
loading its package, or a package that one imports, does: that needs a
check of its own.

Reading a package-level variable reads global state where code can change
what it holds. Outside the standard library, whose changeable variables
code-rulebook lists, that is a variable that:

- is exported, since any package can assign it;
- some function of the package, or a function literal that initialization
  builds and doesn't call on the spot, assigns or changes, directly, through
  its address or through what it points to; or
- holds a pointer, a slice, a map or anything else that refers to other
  storage, which some code of the package lets out: returns it, throws it,
  sends it, stores it anywhere but in a local variable of its own, or passes
  it to code that can keep or change it, such as a callback its caller
  supplies.

```go
var limits = map[string]int{"a": 1}

func Limit(k string) int       { return limits[k] } // proven, without Limits
func Limits() map[string]int   { return limits }    // so any caller can change limits
```

With `Limits` in the package, both fail mutable-ambient-read. Returning a copy
lets nothing out where the check can see that it is one, as it can of
`append([]string{}, names...)` and `maps.Clone(limits)` (below), unless its
elements refer to what the variable's do. Two variables that initialization
can make hold one value, as `var b = a` does, are changed, and let out,
together. A function that changes what another function returned fails
mutable-ambient-read, through the one that lets it out, and not ambient-write.

An entry of the catalog can give conditions on a call's arguments under
which the operation makes no access by one of its ambient effects
(`ambient-effect-free-when`). A call fails on that effect unless the
analyzer shows, from the arguments' types, that it meets every one:

- `not-null`: no argument bound to the parameter can be a nil interface
  value, so `panic("unreachable")` reads no runtime setting and `panic(err)`
  does;
- `holds-no-identity`: no argument can reach a pointer, slice, map, channel
  or function, so there is no address to read;
- `supplies-no-code`: no argument's type, or the type of anything it holds,
  has a method, so the operation runs none of the caller's code;
- `prints-no-identity`: each argument is an error, or prints by what it
  holds, so `fmt.Sprint` prints it with no address. It prints so where its
  type is built only from strings, numbers, booleans, arrays, slices and
  structs, and no type among them has a method that `fmt` runs: `Error`,
  `Format`, `GoString` or `String`. A method of another name, such as the
  marker of a sealed interface, changes nothing;
- `formats-no-identity`: the same for a function that takes a format, where
  a verb prints each error by its `Error` method (`%v`, `%s`, `%q`, `%x` and
  `%X`, and `%w` in `fmt.Errorf`, none with the `#` flag), and none prints a
  slice by `%p`, its address. Any value meets it under `%T`, which prints
  only the name of its type.

So wrapping an error is proven, and printing what an error holds isn't:

```go
func Wrap(err error) error       { return fmt.Errorf("opening: %w", err) }     // proven
func Detail(err error) string    { return fmt.Sprintf("%#v", err) }            // fails mutable-ambient-read
func Extra(args []string) error  { return fmt.Errorf("unexpected: %v", args) } // proven
func Where(args []string) string { return fmt.Sprintf("%p", args) }            // fails mutable-ambient-read
func Unknown(shape Shape) string { return fmt.Sprintf("unknown %T", shape) }   // proven
```

The analyzer reads the verbs of a format that is a constant and takes its
operands in turn. With any other, such as one a parameter gives or one with
`%[1]v` or `%*d`, only a value that shows no identity under every verb
passes, so an error fails, and so does a slice, or a pointer under `%T`. A
call that spreads a slice, `fmt.Sprint(xs...)`, fails. So does a value that
has a `String` method and no `Error` method, such as a `time.Duration` or a `fmt.Stringer`: `fmt` passes over the
`String` method of a `reflect.Value`, which a `fmt.Stringer` can hold, and
prints what it holds.

`fmt` catches what an `Error` method panics with and prints that. A method
that runs `panic(new(int))` would print an address, which no call of `fmt`
shows, so the analyzer takes it that the program has none: the vocabulary's
`caught-throws-are-text` assumption. Nothing checks it yet. `panic` with a
string or an error, and a panic the runtime raises, print the same text each
time and keep to it.

An entry can give conditions of the same kinds under which the operation
reads no identity of a parameter (`identity-ignoring-when`), which the
analyzer takes the same way. `errors.Is`, and `==` on an interface value,
compare pointers by identity, and compare nothing by it where one side's
type is one whose values hold none. So a function that checks for a
sentinel error is proven where the sentinel is a constant, and fails where
it is a variable:

```go
var ErrGone = errors.New("gone") // a pointer, in a variable any package can assign

func IsGone(err error) bool { return errors.Is(err, ErrGone) } // fails

type sentinelError string

func (e sentinelError) Error() string { return string(e) }

const ErrMissing = sentinelError("missing")

func IsMissing(err error) bool { return errors.Is(err, ErrMissing) } // proven
```

The cause of every failure that such a variable of the project's own brings
about ends by saying how to declare it as a constant.

The standard library's sentinel errors, such as `io.EOF` and
`os.ErrNotExist`, are variables too, and nothing can declare them otherwise.
An error built by `errors.New("EOF")` has the same type and text as `io.EOF`
and isn't equal to it, so a function that compares an error it is passed with
one fails for reading that error's identity. The cause ends by saying what to
do instead: compare in the shell, where the error arrives, and pass on a value
of your own.

```go
func IsEOF(err error) bool { return errors.Is(err, io.EOF) } // fails
func Done() error          { return io.EOF }                 // proven
```

Finding a key in a map compares it by `==` with the keys the map holds, so
reading, assigning or deleting an element reads the identity of the map's
keys as well as of the key given, unless that key's type is one whose values
hold none. A map literal with two keys or more compares them with each other:

```go
func Same(p, q *T) bool                          { m := map[*T]bool{p: true}; return m[q] }    // fails for p and q
func Count(p, q *T) int                          { return len(map[*T]bool{p: true, q: true}) } // fails for p and q
func Lookup(m map[*T]bool, q *T) bool            { return m[q] }                               // fails for m and q
func ByName(m map[string]bool, name string) bool { return m[name] }                            // proven
```

The analyzer doesn't tell a map's keys from its elements, so a parameter that
such a map holds only as an element fails too.

A copy that the standard library makes is the function's own to change. The
catalog says which functions give one (the `new-collection` guarantee), such
as `slices.Clone`, `maps.Clone` and `slices.Concat`. The copy is shallow, so a
change to what its elements refer to is still a change to the original's:

```go
func With(m map[string]int) map[string]int { c := maps.Clone(m); c["a"] = 1; return c } // proven
func Zero(ps []*T)                         { c := slices.Clone(ps); c[0].N = 0 }        // fails for ps
```

Rearranging the copy changes only the copy. A function's verdict names the
parameters it changes only in the storage that the argument itself refers
to (`Verdict.ShallowChangedParameters`): the elements of a slice, the fields
that a pointer points to, the entries of a map. `slices.SortFunc` and
`slices.Reverse` are such functions, and so is one of the project's own that
changes its parameter only by name, never binding it to another value. A
call to one changes only what its argument refers to:

```go
func Sorted(ps []*T) []*T { c := slices.Clone(ps); slices.SortFunc(c, byN); return c } // proven
func Sort(ps []*T)        { slices.SortFunc(ps, byN) }                                 // fails for ps
```

Where the argument can hold code (it is or reaches an interface or a func),
the callee may have put a value there whose methods change what they are
passed. So the call is taken to change everything the argument reaches,
unless the verdict also names the parameter among those that the function
fills only with what its arguments hold (`Verdict.ArgumentFilledParameters`).
Sorting, reversing and swapping only move values that are already there, so
the copy holds only code that the caller passed:

```go
func Sorted(ks []Keyer) []Keyer { c := slices.Clone(ks); slices.SortFunc(c, byKey); return c } // proven
func fill(ss []Setter)          { ss[0] = Plain{} }                                         // puts its own code there
func Filled(ss []Setter, t *T)  { c := slices.Clone(ss); fill(c); c[0].Set(t) }             // fails for ss and t
```

A function fills a parameter only with what its arguments hold when every
value that it stores there, where the place can hold code, comes from its
parameters or is a zero value, which carries no code: `nil`, `T{}`, or
what `clear` and `delete` leave. That holds of `append`, `copy` and a send
on a channel too, judged by the values they store, and so of
`slices.Delete`, which binds its parameter to a part of itself: a parameter
that a function binds only to a part of itself, or to what `append` gives
from one, still refers to its argument's storage or to storage `append`
made. A call to a function that doesn't say the same of the parameter it
is passed counts against it. The same guard holds for a value of a type parameter whose
constraint names methods, or which the callee puts in an interface, from
where it can take a value of another type. For a catalogued function, which
parameters it changes only shallowly, and which it fills only with what its
arguments hold, comes from its body, as what it gives does. A function that
reaches code with no Go body to read names neither.

`maps.Keys` and `maps.Values` read the order the runtime chooses for a map,
and the catalog says that they read nothing else (`unordered-sequence`). Where
one is passed straight to a call that gives the same for every order, the call
reads nothing. The catalog says when that is so (`order-ignoring-when`): for
`slices.Sorted`, where elements that tie can't be told apart
(`ties-interchangeable`), which the analyzer shows of strings and integers:

```go
func Keys(m map[string]int) []string      { return slices.Sorted(maps.Keys(m)) }               // proven
func Floats(m map[float64]int) []float64  { return slices.Sorted(maps.Keys(m)) }               // fails mutable-ambient-read: 0 and -0 tie
func ByLen(m map[string]int) []string     { return slices.SortedFunc(maps.Keys(m), byLength) } // fails mutable-ambient-read: "a" and "b" tie
func Unsorted(m map[string]int) []string  { return slices.Collect(maps.Keys(m)) }              // fails mutable-ambient-read
```

The analyzer doesn't follow the order of statements, so a function that
collects the keys first, in a loop or by `slices.Collect`, and then sorts them
fails.

The runtime chooses what lies at an address. So converting a `uintptr` to an
`unsafe.Pointer` fails mutable-ambient-read by itself, even where the code only
returns the pointer, since whoever gets it can read what is there. Assigning
what it points to fails ambient-write too, since that can be anything.
Converting a pointer to a `uintptr` reads the address that the runtime chose,
which is the pointer's identity. The catalog has no entry for `unsafe.Add`,
`unsafe.Sizeof`, `unsafe.Alignof` or `unsafe.Offsetof`, so a call of one that
isn't a constant fails as code the check can't tell:

```go
func Read(u uintptr) int               { return *(*int)(unsafe.Pointer(u)) } // fails mutable-ambient-read
func Pointer(u uintptr) unsafe.Pointer { return unsafe.Pointer(u) }          // fails mutable-ambient-read
func Write(u uintptr)                  { *(*int)(unsafe.Pointer(u)) = 1 }    // fails mutable-ambient-read and ambient-write
func Address(p unsafe.Pointer) uintptr { return uintptr(p) }                 // fails mutable-ambient-read, and identity-reading for p
```

Converting an `unsafe.Pointer` to a `*T` rereads what it points to as a `T`.
That changes nothing by itself where the analyzer shows that the storage starts
with what a `T` holds, by the sizes of the build it checks:

- The `unsafe.Pointer` was converted from a pointer to a type `S`, there or
  where the code assigns it to a local variable, every assignment of which
  counts, one that a return statement makes to a named result among them.
- `T` is `S`, or is no larger than `S`, asks for no stricter an alignment, and
  has the same at each place: a number of any type where `S` has numbers, such
  as a `uint64` for a `float64` or a `[2]uint32` for a `uint64`; padding, or a
  blank field, where `S` has either; and where `S` has anything else, such as a
  pointer, a string, a slice, an interface or a bool, a value that is one of
  `S`'s too.
- A value is one of `S`'s where it has the same underlying type, or where both
  are pointers, or both slices, to types of which that holds in turn: a
  `[]float64` for a `[]Celsius`, or a `*link` for a `*node` where the two
  structs lay out the same. Code that has the pointer can assign a value there,
  which code that uses the storage as an `S` then follows, so it has to hold
  the other way round too, and the elements of two slices have to be of one
  size. Where the code only loads the value, as `*(*T)(p)` and `(*T)(p).F` do
  and `q := (*T)(p)` doesn't, it can assign nothing, and a `*first` can stand
  for a `*pair` that starts with what a `first` holds.
- Code that only loads the value can read a bool as a number of one byte, which
  is 1 or 0, and a slice of such bytes as a string, which
  [shares the slice's bytes](#strings-that-share-a-slices-bytes).
- Where a type parameter is involved, that holds for every type that its
  constraint allows. One that stands inside a struct or an array shows
  nothing, unless `T` is `S`.

Any other such conversion fails, even where the code only returns the pointer,
on the items that the catalog names for how `T` differs:

- Where `T` has a number and `S` an address, or a value that holds one, such as
  a pointer, a slice, a string or an interface, it fails mutable-ambient-read
  and identity-reading. Since the code can write a number there, what it
  later changes through that value can be anything.
- Where `T` is larger or asks for a stricter alignment, or has such a value
  where `S` has a number, or a number where `S` has padding, it fails
  mutable-ambient-read. Assigning what the pointer points to fails
  ambient-write too.
- Where they differ in another way, as a number does from a bool that the code
  can write, a string from a slice that it does more than load, or two maps,
  channels, functions or interfaces of different types, it fails as code the
  check can't tell. So does one whose `S` the code doesn't show, as where the
  `unsafe.Pointer` is a parameter, a field or the result of a call, since a
  caller can pass a pointer to anything.

```go
func Bits(f float64) uint64           { return *(*uint64)(unsafe.Pointer(&f)) }    // proven
func Floats(s []Celsius) []float64    { return *(*[]float64)(unsafe.Pointer(&s)) } // proven
func Bit(b bool) uint8                { return *(*uint8)(unsafe.Pointer(&b)) }     // proven
func FromNumber(u uintptr) int        { return **(**int)(unsafe.Pointer(&u)) }     // fails mutable-ambient-read
func Address(p *int) uintptr          { return *(*uintptr)(unsafe.Pointer(&p)) }   // fails mutable-ambient-read, and identity-reading for p
func Larger(p *int) [4]int            { return *(*[4]int)(unsafe.Pointer(p)) }     // fails mutable-ambient-read
func Unaligned(a [8]byte) uint64      { return *(*uint64)(unsafe.Pointer(&a)) }    // fails mutable-ambient-read: can fault, by the address of a
func Wider(s []uint32) []uint64       { return *(*[]uint64)(unsafe.Pointer(&s)) }  // fails as code the check can't tell: the elements differ in size
func Flag(b *bool) *uint8             { return (*uint8)(unsafe.Pointer(b)) }       // fails as code the check can't tell: the code can write 2 there
func Unseen(p unsafe.Pointer) int     { return *(*int)(p) }                        // fails as code the check can't tell: p can be to anything
```

The fields of `reflect.SliceHeader` and `reflect.StringHeader` are numbers, so
converting a pointer to a slice or a string to a pointer to one fails too. The
analyzer fails some code that does no harm: a value that the code loads
through a pointer it first assigns to a variable, a slice read as one whose
elements are of another size, and a string read as a slice.

### Where a slice's storage starts

`unsafe.SliceData` gives a pointer to where a slice's storage starts, which for
a slice with room for no element is wherever the runtime chose. So the pointer
alone fails mutable-ambient-read, and assigning what it points to fails
ambient-write too. `unsafe.String` and `unsafe.Slice` take as many bytes or
elements from a pointer as the code asks for, and whatever lies past the
storage is the runtime's choice as well. The catalog frees a call of one that
takes its pointer straight from `unsafe.SliceData` or `unsafe.StringData`,
with the length of the same slice or string as its count, and frees the call
that gave the pointer with it: the call then takes the slice's own elements
and nothing else. The analyzer shows that where the two are written alike, of
variables, fields, elements and parts of slices alone:

```go
func View(b []byte) string          { return unsafe.String(unsafe.SliceData(b), len(b)) } // proven, and a string can share b
func Same(b []int) []int            { return unsafe.Slice(unsafe.SliceData(b), len(b)) }  // proven
func Longer(b []byte, n int) string { return unsafe.String(unsafe.SliceData(b), n) }      // fails mutable-ambient-read, and identity-reading for b
func Start(b []byte) *byte          { return unsafe.SliceData(b) }                        // fails mutable-ambient-read
func Bytes(s string) []byte         { return unsafe.Slice(unsafe.StringData(s), len(s)) } // fails as code the check can't tell

func Kept(b []byte) string { // fails mutable-ambient-read, and identity-reading for b
	p := unsafe.SliceData(b)
	return unsafe.String(p, len(b))
}
```

A string made so shares the slice's bytes, and the analyzer judges it as the
next section says. No code may change a string's bytes, and the analyzer
doesn't follow them, so a pointer that `unsafe.StringData` gives fails as code
the check can't tell wherever the code does more with it than make a string of
the same bytes.

### Strings that share a slice's bytes

Go's code takes it that a string's bytes never change: a map finds a key by
the hash of its bytes, with a seed that the runtime chose, and the compiler
drops a copy of a string where only a change could tell. A slice's storage
reread as a string, or a string that `unsafe.String` makes from where that
storage starts, gives a string that shares the slice's bytes, so it is a
string only while nothing changes them. The analyzer doesn't follow strings, so
it asks that of every change that can come once the string is made, whether or
not the code still has the string then:

```go
func View(b []byte) string { return *(*string)(unsafe.Pointer(&b)) } // proven, and a string can share b

func Build(n int) string { // proven
	b := make([]byte, n)
	for i := range b {
		b[i] = 'a'
	}
	return View(b)
}

func Counts() int { // fails as code the check can't tell
	b := []byte("a")
	m := map[string]int{View(b): 1}
	b[0] = 'b' // the key's bytes change, and the map may find it or not
	return m["b"]
}
```

- Where the bytes are a parameter's, the function's caller can change them
  later. The verdict names the parameter (`SharedParameters`), and a caller
  answers for what it passes there as for a string that it made itself. Its
  own parameter it passes on to its caller in turn.
- Where the function built the bytes, in a slice or in an array of a local
  variable, it fails unless the analyzer shows that each change to them comes
  first: in an earlier statement, or in what the string is made of, as in
  `View(append(b, '!'))`. A change in a loop that also makes the string, in a
  function literal, in a deferred call, or in a function with a `goto`, can
  come again later, so it fails. So does a change by the call that makes the
  string.
- It fails too where code can still reach the bytes as a slice once the
  function has returned, or the function hands them to code the analyzer
  doesn't read: where it returns them or stores them in what a parameter
  refers to, or passes them to a func value or an interface's method.
- It fails where a caller's code gave the bytes, since that code can change
  them the next time it runs: what a func value or an interface's method that
  a parameter holds returns or passes to a function literal, and what a range
  over a function gives.
- It fails where the bytes are a package-level variable's, and anywhere in
  global initialization code, since nothing orders the code that can change
  them.
- A function that shares a parameter's bytes fails where code reaches it other
  than by a call that names it: where code takes it as a value, or puts a value
  with such a method in an interface. Nothing there says whose bytes the
  string shares.

Each of these fails as code the check can't tell, since the catalog records
no operation for it. The analyzer doesn't follow the order of statements
further than this, so it fails some code that does no harm, such as a buffer
that a loop fills and reads as a string each time round.

What code does with a value of a type parameter is judged by every type that
the parameter's constraint allows, whether the constraint names the type
itself or embeds another that does. A constraint that allows every type, or
every comparable one, allows those that hold an identity:

```go
type Set interface{ ~map[*T]bool }

func In[M interface{ Set }](m M, q *T) bool  { return m[q] }   // fails for m and q
func Same[K comparable](a, b K) bool         { return a == b } // fails for a and b
func Equal[K ~int | ~string](a, b K) bool    { return a == b } // proven
```

The catalog is complete for some packages and partial for others
(`partial-for`, today `reflect` and `regexp`). A function of a complete
package is judged by its entry alone, except for what its body says of the
code that it gives and of the code that it runs of what its caller's code
gives, which no entry records. A function of a partial package is
judged by its entry where it has one, as `reflect.TypeOf` and
`regexp.MustCompile` have, and by its body otherwise, as every function of
a standard-library package the catalog doesn't list is.

Naming a declaration of the project's own that the build selects fails
item 1: another build of the same source can hold another declaration of
that name, so the name reads the build's choice. The build selects a
declaration in a file with a build constraint (a `//go:build` or `// +build`
line, or a file name ending in an operating system or an architecture, such
as `_linux.go`), and a constant, variable or type declared from one. The
project's own is every package in a module with no version: the module
being built and the modules of its workspace. What a dependency selects by
build is a platform-variance, and fails nothing.

The check is sound, not complete: what it proves is purity-preserving under
the vocabulary's assumptions, and some purity-preserving functions fail it.
It follows what the code stores to the storage it stores it in, so a
parameter stored through one name for a pointer, slice, map or variable is
reached through every other, and one that a return statement assigns to a
named result is reached by a deferred function literal that names the result.
It keeps neither the order of the code nor which field or element holds what,
so a function that stores a parameter in a value it builds and then changes
something else that value reaches fails.
A call can store what it passes only in what the callee's verdict says it can
change, or in anything it passes where the callee has no verdict, reaches
foreign code or runs code the call supplies. Code the function's caller
supplied can store what it holds only in what the function built: storing it
in an argument would be a change that code outside the call could tell, and
no function is judged on arguments whose code makes one. That holds whether
the function runs that code itself or passes it to a declared function that
does, as `errors.Is(err, io.EOF)` does with `err`'s `Is` method.
One of those assumptions is that the code it reads is the code that runs.
It reads one build, so it shows nothing of the code a dependency declares
for another build, or of global initialization code in a file another build
selects: run it once for each platform the program is built for.

## Using it

```go
provenpurityAnalyzer, err := provenpurity.NewAnalyzer()
// list it in your analyzer's Requires, then:
res := pass.ResultOf[provenpurityAnalyzer].(provenpurity.Result)
v, ok := res.VerdictOf(fn) // any *types.Func: local, imported or cataloged
if ok && !v.Proven() {
	for _, f := range v.Failures {
		// f.Aspect, f.Parameter, f.Cause, f.Position, f.Via, f.Uncataloged
	}
}
```

`Failure.Uncataloged` names each function of the standard library with no
entry in the operation-catalog through which code outside the standard
library reaches the failure, such as `net/netip.ParseAddr`. The analyzer
judged that function by reading its body; a vetted catalog entry for it
would replace that reading.

It names each by how the code reaches it:

- `Named` lists those that the project's code or a dependency's calls, or
  takes as a value.
- `Held` lists the methods that no code names: the code passes a value whose
  type has the method to code that can run any method of it, or builds such a
  value. `fmt.Sprint(w)`, for a `*tabwriter.Writer`, reaches `Flush`, `Init`
  and `Write` so.

A function reached both ways is in both.

The names are complete for the catalog as it stands, though the failures
aren't. A verdict holds one failure for each aspect and parameter through
each function the code reaches, which stands for every failure of that aspect
and parameter through that function, and names every such function that any of
them goes through. Failures that go through none get a failure of their own, so a
function whose every failure names one fails through those functions alone.
A failure names only the outermost such function on its way: what that
function calls inside the standard library, an entry for it would replace
too.

So an entry that says no more than the analyzer read in the function's body
brings no new name. One that says more can: an entry may tag a parameter that
needn't be tagged, and may say what the analyzer couldn't read. Where an
entry for `runtime.SetFinalizer` tags `obj` as code-running, which the body
doesn't show, a call of it runs the methods of what it is passed, and those
with no entry are named from then on.

`Verdict.CodeRunningParameters` names the parameters through which the
function runs code its caller supplies (those that aren't
proven-code-ignoring).

`Verdict.ConvertedTypeParameters` names the type parameters whose values the
function can put in an interface: whoever gives a type argument for one
answers for what that type's methods reach.

The analyzer tells the project's own packages from a dependency's by
`pass.Module`, so the driver must set it: `go vet` does, and a program that
loads with `go/packages` must ask for `packages.NeedModule`. A package the
driver gives no module counts as the project's own, so every declaration it
selects by build fails the functions that name it.

## Developing

Run `devbox run -- task setup` once after cloning: it turns on the git
pre-commit hook in `.githooks/`. Before each commit the hook runs `task
pre-commit`, which applies the fixers (formatting, imports, `go mod tidy`),
then runs vet, golangci-lint, the custom analyzers and the unit tests, as
[go-preset-ianf-strict-2](https://github.com/ianflanagan1/go-preset-ianf-strict-2)
gives them, and adds the fixers' changes to the commit. Stage everything
first (`git add -A`): the hook refuses a commit that leaves changes unstaged
or files untracked. `devbox run -- task check` is CI's version: it changes
nothing, and fails where a fixer would change a file. `devbox run --
task --list` lists the rest.

To run parallel Claude Code sessions, each in its own worktree, start each with
`task agent:start` from the repository root. That needs the agent-worktrees
repository checked out at `~/projects/go/agent-worktrees`; the other tasks work
without it.
