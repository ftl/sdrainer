# The Architecture of SDRainer

This document describes the whole application: what it does, how a user speaks
to it, which parts it has, and why each part works as it does. It also holds the
ways that we tried and did not keep, with the measurement that decided each one.

The document is complete in itself. It points to no other document.

## 1. What SDRainer does

SDRainer is a **CW skimmer**. It listens to a wide part of an amateur radio
band at one time, it finds each station that sends Morse code in that part, it
decodes the text of each of them at the same time, and it reports the callsign
of each station that calls CQ.

An operator in a contest wants to know which stations call CQ, and on which
frequency. A skimmer gives that list without a human at the receiver. SDRainer
is the free equivalent of the programs that do this on other systems.

### 1.1 The way of the data

```
an SDR gives IQ samples
        │
        ▼
 find each signal in the band          (the detection tier, one time)
        │
        ▼
 follow each signal over the time      (the tracker)
        │
        ▼
 decode the text of each signal        (the decode tier, one time for each channel)
        │
        ▼
 find the callsign of the station that calls CQ
        │
        ▼
 report it as a spot
```

### 1.2 What SDRainer is not

- It is **not a receiver for a human ear**. It writes text, and it makes no
  audio for a loudspeaker.
- It decodes **only CW**. It does not decode RTTY, PSK or another mode.
- It takes the IQ stream over a network. It reads no sound card and no USB
  device.

### 1.3 The state of the work

The application works and it finds stations on a real band. The quality of the
copy is not yet the quality of a good operator: a measurement against 5
transcribed signals of a real recording gives a character error rate of 0.19 to
0.62. Section 12 holds those values and the reason for each of them.

## 2. The interfaces to the outside

### 2.1 The command line

SDRainer is a headless program. It takes each value from the command line, it
writes its log to the console, and it needs no configuration file.

```
sdrainer <command> [flags]
```

| Command | What it does |
|---|---|
| `tci` | takes the IQ stream of a TCI device and decodes it |
| `kiwi` | takes the IQ stream of a KiwiSDR and decodes it |
| `hpsdr` | takes the IQ streams of an openHPSDR device and decodes them |
| `demo` | makes an IQ stream of 6 signals itself and decodes it |
| `replay` | takes a recorded IQ stream from a file and decodes it |
| `listen` | makes an audio file of one signal of a recorded IQ stream |
| `prepare` | makes the audio files and the empty transcriptions of a whole recording |
| `version` | writes the version |

**The flags of each command**, so the flags of the root command:

| Flag | What it does | Default |
|---|---|---|
| `--cluster` | start the telnet server of the DX cluster | off |
| `--cluster-address` | the address and the port of that server | `:7373` |
| `--cluster-call` | the callsign that stands on each spot | `local-#` |
| `--spot-every` | the time after which a callsign gives a spot again | 1 min |
| `--service` | start the gRPC server | off |
| `--service-address` | the address and the port of that server | `:35369` |
| `--scope` | give the spectral frames to the gRPC server | off |
| `--record` | write the IQ stream into this file | — |
| `--debug` | write the log to the console (hidden) | off |
| `--pprof` | start pprof (hidden) | off |

**The flags of `tci`:** `--host` (default `localhost:40001`), `--trx` (the index
of the receiver), `--all-trx` (one pipeline for each receiver of the device, and
`--trx` then has no effect), `--threshold` (the level above the noise floor that
makes a peak, in dB, default 10), `--show-spots` (put each callsign on the
panorama of the TCI device), `--trace-tci` (hidden), `--contest`.

**The flags of `kiwi`:** `--host` (default `localhost:8073`), `--username`,
`--password`, `--center` (the center frequency), `--threshold`, `--contest`.

**The flags of `hpsdr`:** `--host` (the address of the device, empty looks for
one on the local network), `--center` (one frequency for each receiver, separated
by a comma), `--sample-rate` (48000, 96000 or 192000), `--threshold`, `--contest`.

**The flags of `demo`:** `--center`, `--noise`.

**The flags of `replay`:** `--iq-filename`, `--iq-sample-rate` (default 12000),
`--center` (0 gives each frequency as an offset), `--threshold`, `--realtime`,
`--contest`, `--json` (JSON lines on stdout, see section 8.5).

**`--contest` holds for each of the four sources that decode a band.** It takes the
additional word that the operators of one contest put into their call, for example
`--contest=cwt` for the CWops Mini-CWT and `--contest=yo` for the YO HF DX
contest. Section 6.5 says what the callsign stage makes of it.

**The flags of `listen`:** `--iq-filename`, `--iq-sample-rate`,
`--signal-offset` (the offset of the signal from the center, in Hz),
`--out-filename`, `--pitch` (the tone of the audio, default 600 Hz).

**The flags of `prepare`:** `--iq-filename`, `--iq-sample-rate`.

> **Decision: no configuration file.** Each value comes from a flag. A
> skimmer runs as a service with one set of values, and a flag is sufficient for
> that. A file would need a format, a reader and a rule for the order of the two
> sources.

### 2.2 The telnet server of the DX cluster

With `--cluster` the program opens a telnet server. A logging program connects
to it and it reads the spots in the format of a DX cluster:

```
DX de local-#:   14023.1  EN35UKR      CW 24 WPM 25 dB                1042z
```

The server asks each new connection for a callsign, and it then sends each spot
to it. A callsign gives a spot again only after `--spot-every`, so that one
station on one frequency does not fill the list.

**A new connection first gets the stations that are there now.** The server holds
the last spot of each station that still has a channel, and it sends that list
after the connection gave its callsign, the lowest frequency first. Without it a
client that connects sees an empty band until the next station starts.

A list of the spots of the last minutes cannot do that work: the pipeline reports
the callsign of a running station one time, and again only when it finds a better
one, so a station that runs for one hour made its spot one hour ago. Those are
exactly the stations that a new connection needs.

**A station leaves that list when its channel goes away**, thus after
`DeadTimeout`, or after `CallsignTimeout` when the station does not give its
callsign any more. A channel that is `IDLE` keeps its spot, because an operator
makes pauses and the station is still there.

> **Decision: the format of the DX cluster and not a format of our own.** Each
> logging program already reads this format. A new format would need a change
> in each of those programs.

### 2.3 The gRPC server

With `--service` the program opens a gRPC server with two services. Both send a
stream, and a client reads it as long as it wants.

**`ChannelService`** gives the events of each channel:

| Event | What it holds |
|---|---|
| `ChannelCreated` | a new channel: its id, frequency, SNR and state |
| `ChannelStateChanged` | the channel with its new state |
| `ChannelCharacterReceived` | the channel, one character, and the offset of that character in the stream of IQ samples |
| | the character is a letter, a digit, a space, `\n` for the end of an over, or U+FFFD for a character that the decoder could not read |
| `ChannelRunningCallsignDetected` | the channel with the callsign of the running station |
| `ChannelQualityChanged` | the channel whose quality tag changed |
| `ChannelDestroyed` | the channel that goes away |

**`ScopeService`** gives the spectral frames and the time frames of the inner
work: the spectrum, the noise floor, the level of the detector and the keying of
a demodulator. It needs `--scope`, because each frame is a message with one
value for each bin, and that makes a load that a normal run does not need.

> **Decision: a stream of events and not a query.** A consumer of a skimmer
> wants each character at the moment it arrives. A query would give a list and
> the consumer would need to find what is new in it.

> **Decision: the position of a character in samples, and not a time.** The
> decoder gives a character at the **end** of that character, so a clock would
> show it too late. The position in the stream is exact, and it does not depend
> on the load of the machine. A consumer that wants a time calculates it from
> the position and the sample rate.

### 2.4 The markers of the TCI device

With `--show-spots` the `tci` command puts each callsign that it finds on the
panorama of the TCI device, as a spot with the name `>CALLSIGN<`. With
`--show-listeners` it also puts a marker on each channel. Both go away with the
channel.

This works only with a TCI device, because the protocol of that device holds the
commands for it.

### 2.5 The file of a recording

`--record` writes the IQ stream into a file: the samples of I and Q one after
the other, as `float32`, little endian, without a header. The `replay` command
and the `listen` command read that file.

> **Decision: no header in the file.** The commands take the sample rate as a
> flag. A wrong value gives a wrong result without a message.

The two commands also read a WAV file with 32-bit float samples on 2 channels, I
left and Q right. Its data chunk has the same layout as a recording. The reader
finds a WAV file from `RIFF` and `WAVE` at the start of the file, so no flag is
necessary. A WAV file with other samples gives an error. The commands do not use
the sample rate of the WAV header, so `--iq-sample-rate` must agree with it.

## 3. The structure

```mermaid
flowchart TD
    subgraph sources["the sources of the IQ stream"]
        TCI[tci]
        KIWI[kiwi]
        DEMO[demo]
        REPLAY[replay]
    end

    subgraph pipeline["pipeline: the two tiers"]
        STFT1["STFTStage<br/>the detection tier"]
        DET["DetectionStage<br/>noise floor, peaks"]
        TRACK["TrackerStage<br/>the channels"]
        STFT2["STFTStage<br/>the decode tier"]
        DEC["DecodeStage<br/>one decoder for each channel"]
        CALL["CallsignStage<br/>the running station"]
    end

    subgraph out["the outputs"]
        CLUSTER["cluster<br/>telnet DX cluster"]
        GRPC["scope<br/>gRPC"]
        CONSOLE["the console"]
        REC["iq.Writer<br/>--record"]
    end

    sources -->|IQData| STFT1
    sources -->|IQData| STFT2
    STFT1 --> DET --> TRACK
    TRACK -->|the frequency of each channel| DEC
    STFT2 --> DEC
    DEC -->|each character| CALL
    TRACK --> GRPC
    DEC --> GRPC
    CALL --> CLUSTER
    CALL --> GRPC
    DEC --> CONSOLE
    sources --> REC

    CW["cw: the demodulator and the decoder"]
    DSP["dsp: FFT, filters, the noise floor"]
    DEC -.uses.-> CW
    STFT1 -.uses.-> DSP
    DET -.uses.-> DSP
```

**The packages**, and what each of them does:

| Package | What it holds |
|---|---|
| `main`, `cmd` | the command line, and the wiring of a source to the pipeline and to the outputs |
| `core` | the types that each part uses: `Channel`, the interfaces of the listeners, `Spotter`, `ScopeService` |
| `dsp` | the mathematics: FFT, the noise floor, a Goertzel filter, a mixer, a low-pass filter, a rolling history |
| `pipeline` | the stages of the processing, and the configuration of them |
| `pipeline/generator` | an IQ stream of CW signals that a test makes itself |
| `cw` | the demodulator of the keying and the decoder of the Morse code |
| `tci`, `kiwi`, `hpsdr` | the clients of the three SDRs |
| `multirx` | the rules of a source that runs more than one receiver |
| `demo`, `replay`, `listen`, `prepare` | the four commands that need no SDR |
| `iq` | recording of IQ streams into files: a writer and a reader |
| `cluster` | the telnet server of the DX cluster |
| `scope` | the gRPC server and its client |
| `notify` | one function that gives an event to each listener that wants it |
| `cli` | helpers for the the command line interface |

### 3.1 The two tiers

**This is the decision that gives the application its shape.** The pipeline
makes two spectral analyses of the same IQ stream at the same time:

**The two tiers take the same IQ stream at the same sample rate.** Only the
window and the hop are different. No tier resamples, and no tier moves a signal.

| | the detection tier | the decode tier |
|---|---|---|
| The window, at 48 kHz | 4096 samples | 1024 samples |
| The hop, at 48 kHz | 1024 samples | 256 samples |
| One bin | 11.72 Hz | 46.88 Hz |
| One frame | 21.33 ms | 5.33 ms |
| What it must do | separate two stations that stand near each other | follow the keying of a fast signal |

**The two sizes follow the sample rate**, so the bin width and the time of one
frame are the same at each rate that SDRainer supports:

| Sample rate | The detection tier, window / hop | The decode tier, window / hop |
|---|---|---|
| 12 kHz | 1024 / 256 | 256 / 64 |
| 24 kHz | 2048 / 512 | 512 / 128 |
| 48 kHz | 4096 / 1024 | 1024 / 256 |
| 96 kHz | 8192 / 2048 | 2048 / 512 |
| 192 kHz | 16384 / 4096 | 4096 / 1024 |

Each value is a count of samples. The **window** is the count of the samples of
one FFT, and the **hop** is the distance from one window to the next one.

Each line of that table gives 11.72 Hz for each bin of the detection tier and
46.88 Hz for each bin of the decode tier, and 21.33 ms and 5.33 ms for one
frame. The reason is section 4: the window of the detection tier comes from
`BinWidth`, the window of the decode tier comes from `MaxWPM`, and both are a
count of **seconds** that the rate then makes a count of samples.

One analysis cannot do both. A window that is long enough for a fine frequency
gives a time that is too coarse: at 21.3 ms one dit of a signal at 40 WPM is
1.4 frames, and the decoder then sees no keying. A window that is short enough
for the time gives bins of 47 Hz, and two stations that stand 50 Hz apart fall
into one bin.

**The decoder needs approximately 2.25 ticks for each dit.** A measurement of a
transmission of 231 characters gives an error rate of 0.004 down to 50 WPM,
which gives 2.3 ticks, and 0.965 at 60 WPM, which gives 1.9 ticks.

**A window that is longer than one dit is the harder limit.** The keying is then
no longer visible, whatever the count of the ticks is. The window of the
detection tier is 85.3 ms at 48 kHz, and one dit at 20 WPM is 60 ms, so that
tier alone cannot supply the decoder at a usual speed of a contest: its limit is
14 WPM.

The length of one dit in ticks, at 48 kHz:

| | Window | Hop | One tick | 20 WPM | 40 WPM | The highest speed |
|---|---|---|---|---|---|---|
| the detection tier | 4096 | 1024 | 21.3 ms | 2.8 | 1.4 | **14 WPM** |
| the decode tier | 1024 | 256 | 5.3 ms | 11.3 | 5.6 | **56 WPM** |

The decode tier does not need a fine frequency, because the tracker already
knows where each station stands. Its window of 21.3 ms gives the limit of 56
WPM, and its ticks alone would permit 100 WPM.

> **The alternative: one downconversion for each channel.** Move each signal to
> 0 Hz with a mixer, filter it, and make the envelope from the filtered signal.
> This gives a filter that stands exactly on the channel, instead of 3 bins on a
> grid of 46.88 Hz.
>
> **We built this way and we measured it, and we do not keep it.** The
> measurement of 2026-08-21 is below. It is complete, and we do not do this
> experiment again.
>
> The chain of one channel was: an NCO to 0 Hz, a FIR low-pass, the square of the
> magnitude, and the mean of 4 values for each hop. It gave one envelope value at
> the rate of the frames of the decode tier, so each part behind it stayed as it
> is and only the source of the envelope changed.
>
> **The copy got worse.** The mean of the character error rate over the 11
> transcriptions of section 12.2, for the width of the filter and for the count
> of the values that make one envelope value:
>
> | The width | 1 value | 4 values | 16 values |
> |---|---|---|---|
> | 100 Hz | 0.505 | 0.497 | **0.466** |
> | 150 Hz | 0.557 | 0.541 | 0.529 |
> | 250 Hz | 0.546 | 0.550 | 0.547 |
> | 400 Hz | 0.552 | 0.570 | 0.565 |
>
> **The two tiers give 0.437**, so each of those 12 settings is worse. The
> downconversion was better than the two tiers on 1 of the 11 transcriptions.
>
> A narrower filter is better, and more values for each envelope value are also
> better. Both point at the noise of the envelope, and not at the keying: a
> narrow filter needs more time and it would smear the keying, and it still won.
> The demodulator of section 7 finds its levels from the envelope of the two
> tiers, and those constants come from a measurement with that envelope. A
> different envelope possibly needs different constants, and we did not measure
> that.
>
> **The load got much worse.** The work for each second of audio at 48 kHz, for
> the decode tier alone:
>
> | Channels | the two tiers | the downconversion |
> |---|---|---|
> | 1 | 4.9 ms | 46.6 ms |
> | 10 | 6.9 ms | 312 ms |
> | 50 | 11.4 ms | 1508 ms |
>
> **The two lines never cross.** The downconversion is more expensive at one
> single channel already, and its cost grows with each channel while the cost of
> the STFT stays almost constant. At 192 kHz with 10 channels it needs 1168 ms
> for each second of audio, so it is slower than real time, where the two tiers
> need 21.5 ms.
>
> The FIR of that measurement uses a ring buffer with a modulo for each tap, and
> a better one is possibly 5 times faster. That does not change the answer: the
> cost for each channel at 48 kHz would still be 6 ms against 0.23 ms.
>
> The values above hold for the cheapest setting, thus 150 Hz and 4 values. The
> setting with the best copy, 100 Hz and 16 values, costs approximately 4 times
> more.
>
> **The two tiers stay.** They cost one FFT for the whole band, the cost does not
> grow with the count of the channels, and they copy better.
>
> The filter of a channel of section 6.4 (2026-12-28) is a different thing: it
> takes the complex values of the bins that the STFT of the decode tier makes
> anyway, and it adds at most 8 of them for each frame. It costs approximately
> 3 % of the pipeline, and not 10 to 100 times more.

### 3.2 One worker for the two tiers

The two tiers give their frames to **one** goroutine. That goroutine holds each
stage, so no stage needs a lock.

```
the source (its own goroutine)
   │ IQData: the STFT of both tiers runs here
   ▼
two channels of frames (32 places each)
   │
   ▼
the worker (one goroutine): detection, tracker, decode, callsign
```

The STFT runs in the goroutine of the source, and only the frames go to the
worker. The decode tier makes 4 frames while the detection tier makes 1.

**The worker takes the frames in the order of the stream.** The frame whose
window ends first comes first, and the detection frame comes first when two
frames end at the same sample. The worker knows the end of the next frame of
each tier from the block size and the hop, so it waits for the tier that comes
next. The decode stage takes its channels in the order of their creation, and
not in the order of a map. The order therefore depends only on the samples, and a
replay of one recording gives the same result each time. That is necessary for a benchmark:
before, the worker took the frames in the order in which they arrived, and two
replays of one band of the vail benchmark (section 8.5) differed in almost each
line of their text.

**`IQData` gives the samples to the STFT in pieces of one hop of the detection
tier.** The worker waits for one tier, so the source must not block on the other
one. One call with many samples would give each detection frame of the call
before the first decode frame, and a full channel of detection frames would then
block the source while the worker waits for a decode frame. A piece gives at
most one detection frame.

> **The alternative: one goroutine for each channel**, as a pool of workers. The
> research proposed it. We did not need it: a measurement gives 87 times faster
> than real time at 12 kHz and 9 times at 192 kHz, each with one core. A pool
> would need a bounded queue for each channel, a rule for the samples that do not
> fit into it, and a mark in the text where they were.

#### The stop

`Stop` closes the two channels of the frames, and a send on a channel that is
closed panics. **A source cannot always stop its stream first:** the TCI client
and the KiwiSDR client give their samples in a goroutine of their own, and a
callback that already runs continues after the command that stops the stream.
The program therefore ended with `panic: send on closed channel` in the STFT.

A lock holds the two apart. `IQData` takes it for reading and `Stop` takes it for
writing, so `Stop` waits for each call of `IQData` that runs, and a call that
comes later finds no channels and does nothing.

**The worker takes the channels as parameters**, and it reads no field of the
pipeline for them. `Stop` sets those fields to nil, and a worker that reads them
would race with that.

**One goroutine gives the samples.** The STFT holds the samples that are left
over in a buffer of its own, so `IQData` is not safe for two callers at the same
time. The lock is a read lock because it holds `IQData` against `Stop`, and not
against a second `IQData`.

## 4. The configuration of the pipeline

`pipeline.Config` holds **13 values**, and each of them is physical: a
frequency, a time, a speed or a ratio. `Derive` calculates each size in samples
and each count in bins and in frames from them.

| Value | What it is | The usual value |
|---|---|---|
| `SampleRate` | the sample rate of the IQ stream | from the source |
| `CenterFrequency` | the center of the band | from the source |
| `BinWidth` | the smallest distance between two stations that must stay separate | 12 Hz |
| `MinWPM` | the slowest speed to decode | 8 |
| `MaxWPM` | the fastest speed to decode | 56 |
| `PeakThreshold` | the level above the noise floor that makes a peak | 10 dB |
| `MinDutyCycle`, `MaxDutyCycle` | the limits of the CW test | 0.15, 0.9 |
| `MaxAutocorrelation` | the limit of the second CW test | 0.4 |
| `NoiseFloorTime` | the time constant of the noise floor | 3 s |
| `DeadTimeout` | the time after which a silent channel goes away | 10 s |
| `CallsignTimeout` | the time after which a channel goes away when its callsign is not heard, also when the channel is not silent | 5 min |
| `MaxDrift` | how fast a signal can move | 2 Hz/s |
| `ScopeFrameRate` | the frames for each second that go to the scope | 10 |

Each other value comes from these:

```
BlockSize        = the smallest power of 2 with SampleRate/BlockSize <= BinWidth
Hop              = BlockSize / 4
DecodeBlockSize  = the largest power of 2 that is not longer than one dit at MaxWPM
DecodeHop        = DecodeBlockSize / 4
FrameInterval    = Hop / SampleRate
CWWindow         = 10 dits at MinWPM
IdleTimeout      = 1.5 x the word gap at MinWPM
ConfirmCount     = MinDutyCycle x CWWindow / FrameInterval
MinKeyingRate    = 1 / (2 dits at MinWPM)
```

**The hop is one quarter of the window.** A Hann window needs an overlap of 75 %
for a result that is smooth over the time. The hop is therefore not a free
value.

> **Decision: 13 physical values, and not 21 values of the implementation.** The
> configuration held `BlockSize`, `Hop`, `NoiseFloorSpan` and each other size
> directly. Two of them were wrong when the sample rate changed: a span of the
> noise floor in Hz gives 21 bins at 96 kHz, where the median needs 43. A value
> that a user cannot reason about does not belong in a configuration.

> **Decision: `DefaultConfig` gives each value.** Each source uses the same
> values, and only `PeakThreshold` comes from a flag. Before that, the demo, the
> kiwi command and the replay command each held their own copy of 11 constants.

### 4.1 The sample rates

The pipeline works with 12, 24, 48, 96 and 192 kHz. A test runs the scene at
each of them.

The load, with 5 channels, on one core:

| Sample rate | Block size | The whole pipeline | Faster than real time |
|---|---|---|---|
| 12 kHz | 1024 | 11.5 ms for each second | 87 x |
| 24 kHz | 2048 | 21.9 ms | 46 x |
| 48 kHz | 4096 | 39.1 ms | 26 x |
| 96 kHz | 8192 | 65.8 ms | 15 x |
| 192 kHz | 16384 | 105.4 ms | 9 x |

The load grows with the logarithm of the sample rate, and not with the width of
the band: one FFT costs `n·log(n)`, and the count of the frames for each second
stays the same.

**The threshold must grow with the band.** A wider band holds more bins, and
each bin can give a false channel. At 10 dB the scene gives no false channel up
to 48 kHz, and above it the threshold needs 12 dB.

## 5. The component: `dsp`

`dsp` holds the mathematics, and it knows nothing about CW. Each type takes a
numeric type as its parameter, so the same code works with `float32` samples and
with an integer frequency.

| Part | What it does |
|---|---|
| `FFT` | a radix-2 FFT: IQ in, spectrum and PSD out |
| `FrequencyMapping` | a bin to a frequency, and a frequency to a bin |
| `FindNoiseFloor` | a moving median over the frequency axis |
| `NoiseFloor` | the same value, smoothed over the time |
| `FindPeaks` | the groups of bins above the floor |
| `Goertzel` | one tone in an audio stream |
| `NCO` | a mixer: it moves a signal by a frequency |
| `LowPass` | a FIR filter with a windowed sinc |
| `RollingHistory` | the last n values, with the maximum, the minimum and the sum |
| `BoolDebouncer` | a state that must stay for n calls before it counts |

**The noise floor is a moving median over the frequency**, and not a mean. A
median ignores a peak inside its span. It breaks when more than one half of its
span holds signal, and one CW signal covers 3 to 10 bins: a span of 11 bins
therefore fails, and the span is 43 bins, so 500 Hz at a bin width of 11.7 Hz.

**The peak of a signal lies between two bins.** A parabola over the peak bin and
its two neighbours gives the frequency with an error below 2 Hz.

## 6. The component: `pipeline`

The pipeline holds the stages, and each stage does one thing.

### 6.1 `STFTStage`

It takes chunks of IQ samples of any length, it keeps what is left over, and it
gives one frame for each hop. A frame holds the spectrum, the noise floor, the
peaks, its number and the position of its first sample in the stream.

**A frame comes from a pool.** The consumer gives it back. A skimmer makes 47
frames for each second at 48 kHz, each with 4096 values, and a new slice for
each of them would give the garbage collector unnecessary work.

**The spectrum holds linear power**, and not dB. Each later step adds values,
and a sum is correct only in the linear domain. The conversion to dB happens
one time, for the display.

### 6.2 `DetectionStage`

It calculates the noise floor of each frame, and it finds the peaks above it.

- A bin is a candidate when it stands `PeakThreshold` above the local floor.
- Adjacent candidates make one group.
- Two groups that stand closer than 40 Hz make one station, because the keying
  sidebands of one signal are that wide.

**The threshold of 10 dB comes from a measurement**, over 30 s of the scene of
the demo:

| The threshold | False channels |
|---|---|
| 10 dB | 0 |
| 8 dB | 70 |
| 6 dB | 1283 |

#### The warm-up of the noise floor

**The first frame decided the whole estimate.** `dsp.NoiseFloor` has nothing to
smooth against at the start, so it took the first frame as its answer, and from
then on its time filter of 3 s needed many time constants to leave a value that
was wrong. A stream that begins with a burst therefore blinded the detection long
after the burst was over, because each bin is compared against this floor.

`pipeline/testdata/test_hpsdr_1_48k.iq`, a recording of a Hermes-Lite 2, shows it:
its stream begins with approximately 1 s that stands **31.3 dB** above the level
of its band, and the floor of that recording then stood more than 3 dB too high
for **26.2 s of its 74 s**. `test_14020_12k.iq` of a KiwiSDR shows the same with
8.6 dB and 5.8 s, and the other four recordings show none. The same path runs on
`ResetNoiseFloor`, so a change of the center frequency pays it as well.

**A burst lifts every bin at once, so the shape of the estimate is right and only
its level is wrong.** The level is one number. `NoiseFloor` therefore collects the
level of each frame of a warm-up of one time constant, and at the end it moves the
whole estimate onto the **median** of those levels, one time. The filter itself
never changes its speed.

The median answers while less than one half of the warm-up holds the burst, and it
answers with the level of the band and not with a value below it.

**Three other ways were measured, and each is worse:**

| The way | What it costs |
|---|---|
| the filter follows a level down 10 times faster, always | 6 channels for the 2 stations of one QSO of the demo scene |
| the warm-up is only faster, by any factor from 2 | a channel beside a station that keys softly, where the test asks for none |
| the warm-up takes the smallest value of each bin | the floor stands more than 3 dB **below** its own level for 1 to 2 s of four recordings |

The first two fail for the same reason: the keying of CW makes the power of a
channel fall in each gap, and an estimate that follows a level down quickly loses
the noise between two marks.

**The warm-up corrects only an error of more than 3 dB.** The level of the warm-up
comes from a median over 64 bins of each frame, and the estimate of the filter
comes from every bin of every frame, so inside a few dB the filter knows the band
better. Correcting anyway costs: the copy of the signal at −13875 Hz of
`test_yo-hf-dx_1_48k.iq` went from 0.133–0.333 over 10 runs to 0.300–0.400, and
that recording begins with no burst at all.

The result: the Hermes-Lite 2 recording goes from **26.2 s to 7.9 s**, the KiwiSDR
recording from 5.8 s to 3.0 s, and no floor of the 6 recordings ever stands more
than 3 dB below its own level.

### 6.3 `TrackerStage`

The tracker makes a channel of each signal that stays, and it follows that
signal over the time.

**The states of a channel:**

```
NEW ──(ConfirmCount detections and the CW test)──> CONFIRMED
 │                                                     │
 │                                        (a peak in each frame)
 │                                                     ▼
 └──(no peak, and not yet CONFIRMED)──> away        ACTIVE ⇄ IDLE ──(DeadTimeout)──> DEAD
                                                       │                           ▲
                                                       └─────(CallsignTimeout)─────┘
```

- A channel becomes `CONFIRMED` after `ConfirmCount` frames with a peak, and
  only when it passes the CW test.
- It goes to `IDLE` after `IdleTimeout`, so 1.5 word gaps at `MinWPM`. An
  operator makes pauses, and a pause is not the end of a transmission.
- It goes to `DEAD` after `DeadTimeout`, and the channel then goes away.
- It also goes to `DEAD` when its callsign is not heard for `CallsignTimeout`.
  Each peak near the channel resets the silence, also a peak of noise or of the
  next station on the same frequency. Thus a channel can stay after its station
  is gone, and it keeps the old callsign: the callsign stage gives the callsign
  with the most hits, and the old callsign has more hits than a new one. The
  time starts with the first callsign of the channel, so a channel without a
  callsign does not go away for this reason. Each hit of the reported callsign
  starts the time again (`CallsignHeard`). When the frequency is still busy, the
  tracker makes a new channel after the CW window, and its callsign stage
  starts without hits.
- `CallsignTimeout` must be long. A running station does not give its callsign
  in each QSO: in a contest, it often sends only "tu". The default of 5 minutes
  is a choice and not a measurement, because no recording of `testdata` is
  long enough.

**A channel holds an absolute frequency**, and not a bin. The center frequency
of the SDR can change while the program runs, and a channel that stays inside
the band then keeps its identity.

**The tracker follows a drift.** The frequency of a channel moves towards each
new peak, with a step that `MaxDrift` limits. The limit holds for each unit of
time, and not for each detection: a CW signal has energy in only a part of the
frames.

#### The CW test

A peak is not always CW. A carrier, a beacon, a data mode and a birdie also make
peaks. The tracker keeps one bit for each frame of the CW window: the detection
stage found a peak, or it did not. Two measures come from those bits, and a
candidate must pass both:

- **The duty cycle**, so the part of the frames with a peak. A carrier gives
  1.0. The limits are 0.15 and 0.9. The lower limit is `ConfirmCount`: a
  candidate must have that count of detections inside one CW window, and
  `ConfirmCount = MinDutyCycle × CWWindow / FrameInterval`. There is no second
  lower limit.
- **The autocorrelation**, which says how much the bits are equal to a copy of
  themselves that stands some frames later. The count of those frames has the
  name **lag**. The tracker takes the **smallest** value over the lags from 1 to
  one dit at `MinWPM`, which is 7 frames at `MinWPM` 8. One dit is one half of
  the period of the slowest keying, so a signal that switches stands against
  itself somewhere inside that range: its marks then lie at the position of its
  gaps, and the value goes towards 0 or below it. A signal that does not switch
  is equal to each copy of itself, and it stays at 1. The limit is 0.4.

Real CW of the scene gives a duty cycle of 0.70 to 0.87 and an autocorrelation
of 0.09 and below. A carrier gives 1.00 and 1.00.

**This test is the most valuable single filter of the pipeline.** Without it
each carrier and each birdie of the band becomes a channel with text.

#### The lower limit of the duty cycle

**The lower limit was 0.07, and that made the test useless against noise.** 0.07
is 4 detections of the 70 frames of one CW window at 12 kHz, and 4 peaks of the
noise inside 1.5 s are common at a threshold of 10 dB over 1024 bins. The
autocorrelation does not help there: 4 single peaks inside 70 frames have no
relation to a copy of themselves, so the value goes to 0 and the candidate
passes.

A recording of 54 s of the 20 m band shows the cost. A human listened to the WAV
file of each channel of it:

| What the human heard | Channels | The duty cycle at the confirmation |
|---|---|---|
| a CW signal | 6 | 0.40 to 0.89 |
| a signal that is not CW | 1 | 0.89 |
| nothing | 67 | 0.06 to 0.26 |

**The two groups do not overlap**, with one exception at 0.26. The limit is
therefore 0.15, and the same recording now gives 9 channels instead of 74.

The value is 0.15 and not 0.30, although 0.30 would remove one channel more. A
signal that a human transcribed in another recording was confirmed with a duty
cycle of 0.19, and the limit must stay below such a value. The measurement of the
character error rate of the 11 transcriptions:

| The lower limit | Channels of the recording | The mean error rate |
|---|---|---|
| 0.07 | 74 | 0.441 |
| **0.15** | **9** | **0.434** |
| 0.20 | 9 | 0.428 |
| 0.25 | 9 | 0.448 |
| 0.30 | 9 | 0.457 |
| 0.40 | 8 | 0.449 |

**The copy does not get worse.** A candidate that the limit rejects does not
disappear: the next peak makes a new candidate, and a station that transmits
reaches the limit in one of the next windows. A measurement shows that directly:
one strong signal was confirmed with a duty cycle of 0.06 before the change,
because its first peak stood in a pause of the station, and its transcription
gives the same error rate after the change.

> **The alternative: a higher threshold of the detection.** It also removes false
> channels, and it costs more. At 14 dB the same recording gives 10 channels, so
> one more than the limit of the duty cycle gives, and it loses each weak signal.
> It also **splits a strong signal into two channels**: at 12 dB to 16 dB the
> station at +480 Hz gives a channel at +476 Hz and one at +480 Hz, because the
> groups of its peak fall apart above the threshold. The limit of the duty cycle
> needs no such trade.

#### What is left

Two channels of that recording still hold nothing, at −3012 Hz and +4719 Hz.
Both stand approximately 2 dB above the threshold and they last long, so their
duty cycle reaches the limit.

**One signal of that recording is not CW and the test cannot see it.** It has a
duty cycle of 0.89 and a smallest autocorrelation of −0.12, and a fast CW signal
of the same recording has 0.89 and −0.14. The width of the signal does not
separate the two either: the measurement gives a mean width of 28 Hz and a
largest width of 105 Hz for the signal that is not CW, and 44 Hz and 129 Hz for
the CW signal. A test that separates them must look at the durations of the
elements, and not at the presence of a peak. Section 13 holds that.

**Two of the three channels of that signal went away with the new limit.** They
were false channels beside it, and not parts of it.

> **The alternative for the autocorrelation: a peak at the dot period.** The
> research proposed that. A peak needs the dot period, and the tracker does not
> know it: the speed comes from the decoder, and the decoder starts after the
> tracker. The smallest value over a range of lags needs no period.

#### The width of a match

A peak belongs to a channel when it stands inside a distance of that channel.
That distance is **80 Hz for a channel** and **2 bins for a candidate**.

> **It was 100 Hz until 2026-12-28.** The filter of a channel (section 6.4)
> hears much less than the 3 bins of before: its second null is near 100 Hz. A
> station 100 Hz beside a channel gave its peaks to that channel, and the filter
> removed its signal, so the station gave no text at all. 80 Hz gives it its own
> channel. 45 Hz and 60 Hz looked better on the vail benchmark (46 of 67), but
> 45 Hz split the stations of the real recordings again:
> `TestRealBandGivesOneChannelForOneSignal` failed, and 5 transcriptions rose
> above their limits, one of them to 0.29 against a limit of 0.13.

The 100 Hz come from the decode tier: it takes the energy of 3 bins around the
frequency of a channel, and those 3 bins are 141 Hz at each sample rate. Two
channels that stand closer than that decode almost the same signal.

> **This value was 2 bins, so 23 Hz, until a measurement showed the cost.** A
> station that drifts, or that has a wide signal, gave more than one channel, and
> each of them held a part of the text: a recording of the 20 m band gave 3
> channels for one station and 2 for another. With 100 Hz the recording gives 10
> channels where it gave 14, and the text of the split stations is together.

> **A false channel beside a real signal sounds like that signal.** The recording
> of the 20 m band gave a channel at −1056 Hz and one at −1194 Hz, and a human
> heard the same station in both WAV files. That looks like a tracker that splits
> a station, and it is not: the channel at −1194 Hz was a false channel of the
> noise, and the filter of the `listen` command is 300 Hz wide, thus ±150 Hz, so
> the WAV file of a channel 138 Hz beside a station holds that station. The lower
> limit of the duty cycle removed that channel.

> **A candidate must keep the narrow width.** With 100 Hz for a candidate too,
> the keying edges of a strong station give peaks over a wide range that make
> **one** candidate together, and that candidate reaches `ConfirmCount`: the
> scene then gave a false channel 225 Hz beside a station.

#### The change of the center frequency

An operator can turn the dial of the SDR while the program runs.
`SetCenterFrequency` takes the new value from any goroutine, and the worker
applies it between two frames. A channel that is still inside the band keeps its
frequency and continues. A channel outside it gets no more peaks, so it goes
through `IDLE` to `DEAD`, as a signal that stopped.

The stage also **drops each frame that waits in the buffer**. Those frames come
from samples of the old band, and the new mapping would give their peaks a
frequency that is wrong by the shift. A candidate needs only `ConfirmCount`
frames, so 85 ms at 12 kHz, and the buffer holds up to 0.68 s: without this
rule a measurement gave 12 false channels in 8 runs, each at the frequency of a
real signal plus the shift.

### 6.4 `DecodeStage`

The decode stage holds one demodulator and one decoder for each channel. It
takes the frames of the decode tier, and it gives each decoder the energy of its
own signal.

**The envelope of a channel comes from a filter on its frequency.** Until
2026-12-28 it was the sum of 3 bins (141 Hz), and a station 25 to 75 Hz beside
a channel filled its gaps: on the vail benchmark (section 8.5), 36 % of the
marks of a station with a neighbour 25 to 49 Hz away merged, and 20 % at 50 to
74 Hz.

The decode tier keeps the complex value of each bin (`NewValueFramePool`).
`channelFilter` takes the value of the bin of the channel in each frame, turns
it back by the phase of the frequency of the channel, and adds the last n
values. The signal of the channel then stands still and adds up, and a signal Δ
Hz beside it turns by 2π·Δ·hop/fs for each frame and cancels:

| n frames of 5.33 ms | First null | A neighbour at 25 Hz | at 50 Hz |
|---|---|---|---|
| 4 | 47 Hz | −4 dB | −23 dB |
| 8 | 23 Hz | −24 dB | −24 dB |

These values come on top of the window of the STFT.

- **n follows the speed.** The sum smears each edge over n frames, so n is
  0.33 of the dit of the decoder (`filterDits`), at most 8: 4 frames at 20 WPM,
  2 at 35 WPM.
- **The phase goes on from frame to frame.** The first version took the phase
  from the absolute offset in the stream. The tracker moves the frequency of a
  channel in small steps, and 1 Hz after 100 s at 96 kHz moves that phase by
  approximately 104 turns: the values inside the filter cancelled, and 12 % of
  the marks broke into pieces, also on the clean band.
- **The cost.** The filter costs approximately 3 % of the pipeline (32.6
  against 31.9 ms for each second of audio at 96 kHz, 0.366 against 0.356 ms
  for each channel). The past frames hold the complex values too, so their
  memory is 3 times larger.

The measurement, with the match width of section 6.3 at 80 Hz:

| | 3 bins, 100 Hz | the filter, 80 Hz |
|---|---|---|
| running stations at 0 dB or more with a spot | 42 of 67 | **45 of 67** |
| stations with a spot, all | 44 | **50** |
| busted spots | 0 | 0 |
| merged marks, neighbour 25–49 Hz / 50–74 Hz | 36 % / 20 % | **21 % / 14 %** |
| split marks, all | 1.3 % | 3.3 % |
| fading band, running stations at 0 dB or more | 3 of 11 | 2 of 11 |
| transcriptions: mean error rate | 0.285 | **0.279** (35 better, 28 worse) |

Three transcriptions rose just above their limits, and they got new limits.

- **More marks break into pieces.** One bin holds more noise than 3, and a
  neighbour that the filter only weakens beats against the signal.
- **A fixed n is worse.** 3 frames for each speed gave 44 of 67 and a mean of
  0.288, 4 frames 44 of 67 and 0.300. 0.25 of a dit gave 41 of 67, 0.4 gave 45
  of 67 and 0.287, 0.5 gave 43 of 67.
- **One bin without the filter is no answer.** It gave fewer merged marks too,
  but more broken and extra marks, and 41 of 67.

**Only an `ACTIVE` channel decodes.** A channel that is idle has no signal, and
its 3 bins hold only noise. The demodulator would take that noise as its two
levels and the decoder would make characters of it: a channel that went idle
gave text until it was dead, so for the whole `DeadTimeout`. The stage gives
such a channel a gap instead.

**The tick must happen even then.** The position of a character comes from the
count of the ticks of its decoder, so a tick that does not happen would move
each later character forwards in the stream.

**A channel outside the spectrum decodes nothing.** The mapping of a frequency
to a bin limits its result to the bins that exist, so a channel outside the band
would decode the noise of the first or the last bin. This happens after a change
of the center frequency, until the tracker sees the channel go idle.

**The stage follows the drift.** The tracker moves the frequency of a channel
and it reports no event for that, so the bins of an envelope would stay at the
frequency of the moment of the creation. The 3 bins hold 141 Hz, which is 70 Hz on
each side of the frequency of the creation, and a signal that drifts leaves that
window. A measurement before this rule shows the wall: a signal that drifts with
2 Hz for each second gave noise after approximately 42 s.

**A new decoder reads the past frames first.** The tracker confirms a channel
one CW window after the first detection of its signal, thus 1.5 s later at the
default `MinWPM` of 8. A decoder that begins at the confirmation loses the
beginning of the transmission, and that is the `cq` of a call. The vail
benchmark (section 8.5) showed first calls that the decoder copied without an
error, except for the first word: `u de do1re do1re do1re + k`. The callsign
stage then waited for the next call, 15 s to 35 s later.

The stage therefore keeps the frames of the last CW window, of one block of the
detection tier, and of one more frame interval: 1.6 s at each sample rate. The
tracker gives the offset of the first detection frame of the signal, and the new
decoder reads the past frames from that offset on before it takes the frame of
now. The state of the channel does not matter for the past frames, because the
tracker saw the peaks of the signal in them.

**A channel that the tracker reports again reads no past frames.** `reviewSNR`
takes a channel back and gives it again (section 6.7), and its first decoder
already gave the text until then. The tracker therefore gives the offset of the
new report for it.

| The sample rate | The bins of a decode frame | The memory of the past frames |
|---|---|---|
| 12000 | 256 | 0.9 MB |
| 48000 | 1024 | 3.6 MB |
| 96000 | 2048 | 7.5 MB |
| 192000 | 4096 | 14.7 MB |

These values hold since the filter of a channel: each past frame holds the
complex value of each bin beside its power, so the memory is 3 times the value
of the first measurement.

The memory is for each pipeline, thus for each receiver, and not for each
channel.

What it gave:

| The measurement | Without the past frames | With them |
|---|---|---|
| vail benchmark: median time to the spot | 17.6 s | 5.3 s |
| vail benchmark: running stations at 0 dB or more with a spot | 36 of 67 | 36 of 67 |
| vail benchmark: stations at 0 dB or more, correct characters | 66.4 % | 67.9 % |
| vail benchmark: stations at 0 dB or more, character error rate | 42.5 % | 42.3 % |
| transcriptions of the real recordings: mean error rate | 0.371 | 0.330 |

> **A station below 0 dB gives more wrong text.** Its character error rate in
> the benchmark went from 113.9 % to 120.8 %. The probable reason, which no
> measurement confirms yet: before, the decoder of a new
> channel began while the channel was not yet `ACTIVE`, so it ticked gaps of 0
> first, and its level of the gaps was 0. A weak mark then rarely reached the
> decision level, and a station that is too weak to decode gave less text. With
> the past frames, the level of the gaps is the level of the noise, and the
> decoder makes characters of a signal that it cannot read. No busted spot came
> from it.

### 6.5 `CallsignStage`

This stage finds the callsign of the **running** station of a channel, so of
the station that calls CQ.

**A valid callsign is not sufficient.** The station that answers a call uses the
frequency of the running station, so the text of one channel holds the callsigns
of both. This is one complete QSO on one channel:

```
> cq a2bc a2bc test     the call
> cq a2bc a2bc test     the call again
< dl0xy                 the answer of DL0XY
> dl0xy 599 123         the report of A2BC for DL0XY
< r 599 001             the report of DL0XY for A2BC
> tu                    A2BC finishes
```

A rule that takes each word that is a valid callsign gives DL0XY as often as
A2BC. In a pileup it gives the wrong answer: many stations answer at the same
time and each of them repeats its own callsign, while the running station sends
its callsign one time.

**The rule uses the words around the callsign.** Only the running station puts
its callsign beside one of the words of a call:

| The word stands | The words | Example |
|---|---|---|
| keyword, before the callsign | `cq`, `test`, `qrl`, `qrl?`, `qrz`, `qrz?`, `tu` | `cq a2bc` |
| keyword, after the callsign | `test` | `a2bc test` |
| filler, between the two | `de`, `dx`, `pota`, `sota`, `wwff` | `cq dx de a2bc` |

**`qrz` is a call, like `cq` and `test`.** Only the running station asks "qrz":
it calls again when it did not copy the station that answered. A channel with a
`qrz` and a callsign therefore holds a station that runs, and `tu` counts there.

**`pota`, `sota` and `wwff` are filler words, like `dx`.** An activator of a park
or a summit calls `cq pota de a2bc`, and without these words the search stopped
at `pota`. A `de` that a slow fist splits into `d e` stopped the search too, so
the stage joins the two pieces to `de`.

The vail benchmark (section 8.5) found both: `cq pota de on5hjx on5hjx k` was
decoded without an error three times and gave no spot. The three rules took the
running stations at 0 dB or more with a spot from 30 to 36 of 67, with no busted
spot.

**A contest gives each call a word of its own**, and `--contest` holds it. "cq cwt
test dl1abc" and "cq yo dl1abc" are the calls of two contests, and the word stands
exactly where a filler word stands: between the keyword of the call and the
callsign. The stage therefore takes it as one more filler word, and it steps over
it like over "de" and "dx".

Without it the search stops at that word: the join of `yo` and `dl1abc` is no
callsign, and the pattern of a keyword on each side of the callsign never closes,
so a station that calls that way gives no spot at all.

**The word also closes a call, like `test`.** `dl1abc dl1abc cwt` is a whole call
and it holds neither `cq` nor `test`, so a word that only fills the place between
a keyword and the callsign would leave that station without a spot. The word
therefore joins `trailingKeywords` as well, and a callsign before it counts.

A measurement over the two recordings with `--contest=yo` shows what that costs:
nothing. `test_yo-hf-dx_1_48k.iq` gives the same 10 callsigns with the rule and
without it, and `test_yo-hf-dx_3_48k.iq` gives 1 to 3 from run to run in both
cases, because its signals are weak.

**It opens no call.** `cwt dl1abc` alone gives nothing, where `test dl1abc` does:
the word stands for the contest and not for the invitation to answer, and a word
of a contest at the beginning of a text is as often the end of the call before it.

`cwt dl1abc test` therefore holds, and it holds through its trailing `test`.

A measurement over the two recordings of the YO HF DX contest with `--contest=yo`:

| The recording | Callsigns without the word | With it |
|---|---|---|
| `test_yo-hf-dx_1_48k.iq` | 8 | 10, and HA4ZS and SP3VT are new |
| `test_yo-hf-dx_3_48k.iq` | 0 to 1 | 2 to 3, and AA2A and EA1WH are new |

The transcriptions of those four hold exactly the pattern: "cq yo test ha4zs",
"cq yo sp3vt", "test yo aa2a" and "yo test ea1wh".

**A filler word counts nothing by itself.** It only holds the place between the
keyword and the callsign, and the search steps over it. The join of the pieces of
a callsign does not take it, exactly as it does not take a keyword.

`de` is a filler word and not a keyword, because it stands in a call as well as
in a QSO: `cq de a2bc` is a call, and `a2bc de dl0xy` means "A2BC, this is
DL0XY". The second form says nothing about which of the two stations runs, and an
operator uses it at the beginning and at the end of each over, so a `de` that
counts by itself gives the station that answers a hit with each over. A `de`
alone, at the beginning of an over, says as little. `dx` is the same case: only
`cq dx` is a call, and a `dx` in the text of a QSO, as in `tnx dx`, says nothing.

**A keyword that also closes a call needs a clean start.** `test` stands on both
sides of the callsign, so `a2bc test` and `test a2bc` are both calls. In a stream
of text the two forms meet, and an ordinary word before such a keyword says that
the keyword closes and opens nothing.

The text `2bc test dl0xy dl0xy dl0xy cq a2bc test dl0xy dl0xy dl0xy` shows why:
the decoder lost the first character of `a2bc`, so `test dl0xy` looks like a
call, and the station that answers took the spot.

**`tu` needs a call on the same channel.** A running station finishes a QSO with
`tu a2bc test`, and a station that answers thanks with the same words and gives
the frequency back. Only a channel that already gave a hit with `cq` or `test`
holds a station that runs.

**A filler word can stand between the keyword and the callsign.** `dx` is such a
word, as in `cq dx a2bc`. The search steps over it, and the join of the pieces
of a callsign does not take it, exactly as it does not take a keyword.

> **A filler word is no keyword.** Only `cq dx` is a call. A `dx` alone in the
> text of a QSO, as in `tnx dx`, says nothing about the station that runs, so a
> callsign behind it counts nothing. A word in the list of the keywords would
> count it.

**`tu` counts only before the callsign.** A running station finishes a QSO with
`dl0xy tu`, and the callsign before that `tu` belongs to the station that
answered.

**A callsign needs 2 hits.** One call gives both at the same time, as in
`cq a2bc a2bc test`: the first callsign stands after `cq` and the second one
before `test`. A pattern with one hit needs a repetition. The reason is the
decoder: it makes wrong characters, above all at the beginning of a
transmission, and a wrong word can be a valid callsign. Such a word is different
in each repetition, and the correct callsign is always the same.

**With `--single-hit`, a callsign that a trailing keyword closes needs 1 hit.**
The short call of a contest, `a2bc test` or `a2bc yo` with `--contest=yo`, gives
only one hit, and its spot waits for the next call. The keyword stands right
behind the callsign, so the callsign is the last word before it, and not a word
at the beginning of a transmission.

> **The option is off by default (2027-01-01).** A test in a real contest gave
> significantly more busted spots, often with one wrong or lost character. One
> hit has no second reading that confirms the callsign. The rule was active
> without an option from 2026-12-28 to 2027-01-01.

A measurement with the vail benchmark (section 8.5) and the real recordings of
`pipeline/testdata`, with `--contest=yo` for the two recordings of the YO HF DX
contest. A spot of a real recording is correct when its callsign stands in the
transcription of a signal within 100 Hz:

| The rule | Benchmark: running stations at 0 dB or more with a spot | Benchmark: median time to the spot | Benchmark: busted spots | Real: correct spots | Real: busted or doubtful spots |
|---|---|---|---|---|---|
| 2 hits for each callsign | 36 of 67 | 5.3 s | 0 | 11 | 1 |
| **1 hit before a trailing keyword** | 36 of 67 | 4.2 s | 0 | 18 | 2 |
| 1 hit of each keyword | 39 of 67 | 0.0 s | 13 | 21 | 4 |

`EK1PMR` for IK1PMR is busted in each row: the decoder lost a dit of the `I`.
`PU2TI` is doubtful, because its transcription is not sure either: `cq pu2t`
and `ru2tin`. The last row adds `OD7J` and `OD7JEST` for OL7J.

> **A limit of the SNR does not make a single hit more robust.** The busted
> spots of "1 hit of each keyword" had 11 to 26 dB, and the correct ones 10 to
> 27 dB. The busted ones are wrong characters and wrong joins of the decoder,
> such as `VK3HWVU3HW` and `OD7JEST`, and not weak signals. A limit of 20 dB
> still left 3 busted spots in the benchmark, and with the rule of the trailing
> keyword it removed no busted spot but 5 correct ones of the real recordings.

The measurement of 2027-01-01, with the DXCC check of the callsign parser and
both seeds of the vail benchmark (section 8.5):

| The rule | Seed 1: running ≥ 0 dB | Seed 1: median time | Seed 2: running ≥ 0 dB | Seed 2: busted spots | Real: correct spots | Real: not confirmed spots |
|---|---|---|---|---|---|---|
| **2 hits (default)** | 46 of 67 | 5.7 s | 56 of 77 | 0 | 14 | 5 |
| 1 hit before a trailing keyword (`--single-hit`) | 47 of 67 | 4.9 s | 57 of 77 | 1 | 18 | 5 |

The 5 spots of the real recordings that are not confirmed stay with 2 hits:
`EK1PMR`, `OE1CIPOEAWCIW`, `OS7J`, `PU2TI` and `II7MGLE`. The decoder read them
the same wrong way two times or more, so the rule of 2 hits does not stop them.

**A candidate gets a hit from each reading, also without a keyword.** A
callsign with 2 hits or more of the keywords (`minCallsignHits`) gets one more
hit each time the decoder reads it, also when no keyword stands beside it
(`countWord` in `pipeline/callsign_stage.go`). The hits never go down, and a
tie changes nothing, so a busted callsign held its channel for some calls: after
one busted call `cq dl1abx dl1abx test`, the correct callsign needed 2 more
calls `cq dl1abc test`, or 4 short calls `dl1abc test`. In a real contest
(2026-12-31), the channels with a busted callsign showed the correct callsign
clearly.

Only a candidate counts. A caller repeats its own callsign, as in
`dl0xy dl0xy`, and one stray hit, for example `tu dl0xy`, must not make it the
running station. A reading therefore confirms a candidate and makes none.

The measurement of 2027-01-01, with 2 hits (the default):

| | Before | With the rule |
|---|---|---|
| Seed 1: running ≥ 0 dB, busted spots | 46 of 67, 0 | 46 of 67, 0 |
| Seed 2: running ≥ 0 dB, busted spots | 56 of 77, 0 | 56 of 77, 0 |
| Both seeds: channels with a changed callsign, spots of callers | 0, 0 | 0, 0 |
| Real: correct spots, not confirmed spots | 14, 5 | 14, 5 |
| Real: time to `V` | | HA4A 23 s → 17 s, AA2A becomes `V` at 81 s |

The rule costs nothing and gives no spot of a caller, but the measurement does
not show its aim: the data has no channel on which a busted callsign comes
before the correct one. The one correction of the real recordings,
`OE1CIPOEAWCIW` to `OE1CIW` at 23 s, comes at the same time with the rule and
without it. A recording of a contest with such channels is necessary to confirm
the effect.

**A callsign that stands more than one time behind the keyword gives the second
hit.** `cq a2bc a2bc` and `test a2bc a2bc` are complete calls with no word behind
the callsign, so the pattern of a keyword on each side never closes for them.
The repetition is the second hit, and such a call gives its spot at the moment of
the second callsign, without a second call.

A station that answers repeats its callsign too, as in `dl0xy dl0xy dl0xy`. That
text has no keyword before it, so it counts nothing.

**An unreadable word can stand between the keyword and the repetition.** The
decoder breaks a word in noise or in a fade, and the search for the callsign
then stopped at that word: OL2HFK of the vail benchmark sent its call 10 times,
the decoder copied the callsign 7 times without an error, and the station got no
spot, because each call held a broken word:

```
cq cq cme de ol2hfk ol2hfk pse k
```

The stage now steps over each word that is no callsign and no keyword. The
repetition is the evidence, so this rule applies only to it: such a call gives
1 hit, not 2. A callsign stops the search, because in `cq de a2bc k dl0xy dl0xy`
the repetition is the answer of another station
(`repeatedCallsignAfter` in `pipeline/callsign_stage.go`).

**A word with one wrong element of `cq` is `cq`.** `cq` has 9 elements
(`-.-.--.-`), and the decoder loses or changes one of them: `fq`, `cä` and
`cme` in the vail benchmark. The stage compares the elements of a word with the
elements of `cq`, and an edit distance of 1 makes the word a `cq` (`isNearCQ`).
A distance of 2 is no `cq`: `cm` has two elements less. Only `cq` has this
tolerance. `test` is also a trailing keyword, and a callsign before it needs
only 1 hit, so a wrong `test` would make a spot at once.

A measurement with the vail benchmark (section 8.5) and the real recordings of
`pipeline/testdata`, as for the single hit above:

| The rule | Benchmark: running stations at 0 dB or more with a spot | Benchmark: median time to the spot | Benchmark: busted spots | Real: correct spots | Real: not confirmed spots |
|---|---|---|---|---|---|
| before | 45 of 67 | 4.7 s | 0 | 18 | 5 |
| unreadable words before the repetition | 46 of 67 (OL2HFK) | 4.7 s | 0 | 18 | 5 |
| **and one wrong element of `cq`** | **47 of 67** (OM1JN) | 4.9 s | 0 | 18 | 5 |

The real recordings give the same spots with each rule. The 5 spots that are
not confirmed are the ones of the table above, plus `II7MGLE` of
`test_hpsdr_1_48k.iq`, which has no transcription.

> **The two rules help less than the analysis promised.** UX2EFI, G3PRA and
> VK3WIC also have a broken call with a correct repetition, but each of them
> has only one such call in the recording. One call gives 1 hit, and a
> callsign needs 2. VK3WIC also lost the gap inside `cq test`, so `cqtest` is
> no keyword.

**A callsign needs a DXCC.** `callsign.Parse` of `ftl/hamradio` takes three
letters before the number, because cty.dat holds such prefixes, for example
`NLD` of Kuwait. The syntax cannot tell them from the join of two words of a
QSO: `tnx 5nn` gives `TNX5NN`. The commands therefore give a callsign parser
over cty.dat to the pipeline (`newCallsignParser` in `cmd/root.go`), and this
parser does not take a word without a DXCC.

A lookup of the DXCC alone is not sufficient. It takes the longest prefix of
cty.dat at the beginning of a word, and nearly each word has one: `TNX5NN` gets
`TN`, the Republic of the Congo. Of all words of the form "two letters, a
number, letters", 91 % get a DXCC, and of all words with three letters before the
number 90 %. The busted spots of the benchmark (`SX9PL`, `U5TXP`) get a DXCC
too.

**A third character before the number must stand in cty.dat.** The ITU gives
each country series of two characters, and cty.dat holds a series by its first
character when one country has all of them: `I` stands for `IA` to `IZ`. A
third character before the number is no part of a series, so the prefix of
cty.dat must hold all three characters, as `NLD` and `3DA` do
(`hasCompletePrefix` in `pipeline/callsign_stage.go`). None of the 2831
callsigns that cty.dat lists one by one fails this rule.

The commands load cty.dat one time (`dxccPrefixes` in `cmd/root.go`) and give it
to the pipeline (`pipeline.Config.Prefixes`), together with the callsign parser
(`pipeline.Config.CallsignParser`). When the load fails, SDRainer writes a
warning and spots with the default parser of `callsign` and without the rule of
the three characters, because a spot is better than no spot. Only
`--ignore-dxcc` stops then. A test without prefixes uses the default parser of
`callsign` and also has no rule of the three characters.

The measurement (2026-12-29): both seeds of the vail benchmark and the real
recordings give the same spots with the check and without it. The check removes
no busted spot of the benchmark. It is the condition for the prefixes with three
letters.

**Two callsigns with the same count give no answer.** The stage waits for the
next hit instead of an answer that it must correct at once.

**An over ends the window of the words.** The decoder marks the end of a
transmission, and the stage then forgets the words that it holds: a keyword of a
call that ended says nothing about a callsign that comes minutes later. The hits
stay, because they hold what the station said over the whole life of the channel.

**A callsign can arrive in pieces.** The decoder writes a space between two
characters when the gap between them is wide, and an operator with a slow fist
sends such a gap inside a callsign: `om1um` then arrives as `o m 1 u m`. The
stage therefore joins the pieces, and it does that in both directions:

- **After a keyword**, as in `cq o m 1 u m`. The stage searches back over the
  pieces for the keyword, because the keyword is then not the word before the
  last piece. It joins each word after that keyword.
- **Before a keyword**, as in `o m 1 u m test`. The stage tries each start from
  the earliest one, so it takes the longest callsign that the pieces give.

Two rules hold that join away from a normal text:

- Each piece has 3 characters or less, so `dl1abc k` gives no callsign
  `DL1ABCK`.
- No piece is a keyword, so `cq o m 1 u m cq` gives no callsign `OM1UMCQ`.

**A join after a keyword grows with each piece**, and a shorter one can already
be a valid callsign: `o m 1 u` gives `OM1U` and the piece after it gives
`OM1UM`. Both would count, and the two would then hold each other back. A longer
join that begins at the same word therefore takes the hit of the shorter one
back. A join before a keyword needs no such rule, because it begins with the
longest one.

**A callsign that stands more than one time in one word gives that callsign.**
The other side of the wide gap: an operator sends the own callsign two or three
times in a row, and one whose gap between the repetitions is no wider than the
gap between two characters gives one word. `dl1abc dl1abc` then arrives as
`dl1abcdl1abc`, and the join of the pieces does the same when the decoder cut
both repetitions apart, as in `cq d l1 abc d l1 abc`.

`callsign.Parse` of `ftl/hamradio` takes such a word: its expression asks for a
prefix, a digit and characters after it that end with a letter, and
`DL1ABCDL1ABC` holds all of that. The spot then carried a callsign that no
station has, and the callsign of the station got no hit at all, because the whole
word was a candidate of its own.

`parseCallsign` stands before each parse of the stage and it takes such a word
apart: a word that is one part repeated 2 to `maxCallsignRepetitions` times gives
that part, if the part is a callsign by itself. It takes the shortest part, so
`DL1ABC` four times gives `DL1ABC` and not `DL1ABCDL1ABC`.

Only an exact repetition counts. A decoder that loses one character of one
repetition gives `dl1abcdl1ab`, which has no period, and such a word stays as it
is: a guess about which part is the callsign would make a callsign out of a word
that holds none.

> **The word `k` is not a keyword.** A running station finishes its call with
> `k`, and that would give a second hit for each call. A station that answers
> also finishes with `k`, and `k` is one character that the decoder makes easily
> out of a wrong character. This is a decision that we can change: it trades a
> faster spot of a slow station against the risk of a spot of the wrong station.

> **This closed a real defect.** A QSO outside a contest holds
> `a2bc de dl0xy tu fer info ... btu a2bc de dl0xy k`, and each over repeats that
> form. While `de` was a keyword the answering station got a hit with each over,
> and a QSO where the running station transmits little gave the wrong callsign.
> Now neither of the two callsigns of such an over counts.

### 6.6 One station in two channels

**Open, with the root cause measured.** A recording of the YO HF DX contest,
`pipeline/testdata/test_yo-hf-dx_1_48k.iq`, gives 62 channels over 31 s, and six
of its 54 transcriptions hold the same text twice: three of those pairs stand
less than 30 Hz apart. The pairs are −11573/−11578, −7447/−7463, −1958/−1971,
−3364/−3478, 14034/14124 and 16515/16544.

#### The two causes

**The width of a candidate is much narrower than the width of a channel.**
`candidateMatchWidthBins` is 2 bins, thus 23.4 Hz, and `matchWidthHz` was 100 Hz
at that time (80 Hz now, section 6.3).
`peakMergeWidthHz` is 40 Hz, so two peak groups of one frame always stand at
least 40 Hz apart. A station whose spectrum gives a second group in one frame —
a strong one, a fast one, one that chirps — therefore gives a peak that lies
outside the width of the candidate, and `matchPeak` makes a second candidate of
it. Both candidates see the keying of the same station, so both reach
`ConfirmCount` inside the same CW window and both become a channel.

A measurement of the birth of each channel of that recording shows exactly that.
Each pair is born farther apart than the width of a candidate, and each ends
inside the width of a channel or near it:

	pair    born apart  ends apart  SNR of the two  time
	8/25       22.7 Hz      5.6 Hz  30.6 / 21.5 dB  both 1.7–30.2 s
	43/33      25.3 Hz     16.7 Hz  28.2 / 14.4 dB  both 2.3–13.9 s
	21/35      43.0 Hz     13.2 Hz  21.9 / 15.5 dB  both 1.8–29.7 s
	31/30      66.8 Hz     28.6 Hz  14.6 / 13.9 dB  10.7–24.1 / 2.2–28.4 s
	40/58     103.0 Hz     90.5 Hz  32.1 / 14.4 dB  15.9–29.7 / 6.4–30.4 s
	54/13     114.9 Hz    114.6 Hz  21.1 / 13.3 dB  both 6.3–30.5 s

**The tracker never merges two signals that it already holds.**
`nearestSignal` keeps a *new* signal away from an existing one, and nothing ever
removes a duplicate that exists. Both channels then live from the same station:
each frame gives its peak to the nearer of the two, so both stay fed, neither
runs into `DeadTimeout`, and `follow` pulls both towards the true peak until they
stand a few Hz apart. Five of the six pairs end closer than `matchWidthHz`, thus
inside the distance at which the configuration itself says that two channels
decode the same signal.

The text is the same because the decode tier took the energy of `envelopeBins`,
thus 3 bins of the decode tier, around the frequency of a channel. Those 3 bins
are 141 Hz, so two channels that stand closer than that see the same keying.
The filter of a channel (section 6.4) came later.

#### What does not work

**Widening the width of a candidate to `matchWidthHz`.** That is the obvious
fix, and section 6.3 holds the measurement against it: with the wide width the
keying edges of a strong station become one candidate that reaches
`ConfirmCount` together, and the scene of the demo gave a false channel 225 Hz
beside a station. The width of a candidate must stay at the jitter of a peak.

**The correlation of the two envelopes.** A pair that comes from one station
looks like it must key together, so the correlation of the two envelopes at lag 0
looks like the measure that separates one station in two channels from two
stations. It is measured and it is wrong: every known pair gives a **negative**
mean correlation (−0.41, −0.29, −0.32, −0.25, −0.12, −0.13), while unrelated
pairs of `test_14018_12k.iq` reach +0.60.

The reason is `matchPeak` itself: one frame gives its peak to the nearer signal
only, so the other one gets `putEnvelope(false)` in that frame. Two channels that
split one station therefore have envelopes that **alternate**, and the measure
points the wrong way. The values of a pair overlap the values of an unrelated
pair, so no threshold separates them.

**A merge at `matchWidthHz`.** This is the value that the first proposal named,
because the comment of `matchWidthHz` says that it is the width inside which two
channels decode the same signal. A measurement over the 71 transcriptions of the
four recordings says that the comment is too generous.

`test_14018_12k.iq` holds two stations at −3683 Hz and −3729 Hz, thus 46 Hz
apart. They are two stations and not one: they send at 31 WPM and at 25 WPM, and
the transcription of −3667 Hz belongs to the weaker of the two. A merge at
`matchWidthHz` removes that station, and its error rate goes from 0.231 to 0.462
— the best copy of that recording.

**And the distance alone cannot separate the two cases at a wider value.** At the
moment at which the second half of a pair appeared, the pairs of one station stood
20, 22, 42, 67 and 99 Hz apart, and the two stations of `test_14018_12k.iq` stood
28 Hz apart. The two ranges lie inside each other, so no threshold above the
jitter of a peak separates them.

**Moving the survivor onto the stronger of the two frequencies.** One of the two
halves stands on the carrier and the other on a sideband of the keying, and the
one on the sideband gives a weaker peak: a pair of the contest recording gives
30.6 dB against 21.5 dB, and another 32.1 against 14.4. The mean SNR therefore
looks like the way to keep the better of the two frequencies.

It is measured and it is worse. The rule fired at three places over the four
recordings, and each of the three made the copy worse: −3667 Hz of
`test_14018_12k.iq` went from 0.231 to 0.462, and −1958 Hz of the contest
recording from 0.277 to 0.319. A higher peak is not a better copy.

#### What the tracker does

**The width of the merge is `CandidateMatchWidth`, thus the jitter of a measured
peak.** Two channels inside that distance are one peak of one station, whatever
else is true, and that is the widest value that the measurement allows.

- `hasChannelNear` in `transition` stops a candidate that stands on a channel
  before it becomes one. The candidate goes away without an event, because no
  listener knows it yet and a pair of `ChannelCreated` and `ChannelDestroyed`
  would say nothing.
- `mergeCloseChannels` runs after the transitions of each frame and merges one
  pair of channels. That is the case of two channels that were born farther apart
  and drifted together, because `follow` pulls both of them onto the peak of the
  same station.
- **The older of the two survives**, and it keeps its own frequency. Everything
  that hangs on the ID of a channel therefore stays: the hits of its callsign, the
  quality of its spot, the spot itself in the DX cluster, and the state of its
  decoder. The younger one gives `ChannelDestroyed`, and each consumer of that
  event cleans up.

#### What it gives, and what is left

The contest recording goes from 62 channels to 60, and `test_14018_12k.iq` and
the two other recordings keep their count. **Two of the six pairs merge**:
−11573/−11578 and −7447/−7463, thus the two that stood 20.4 Hz and 22.3 Hz apart
when the second half appeared.

No transcription of the four recordings gets worse. The values that move between
a run before and a run after stay inside the range that the same transcription
gives from run to run anyway, which section 12 holds, and no limit of
`maxTranscriptionErrorRate` moves.

**Four pairs are left**: −1958/−1971, −3364/−3478, 14034/14124 and 16515/16544.
They stood 42 to 99 Hz apart at the moment of the merge, thus in the range where
the distance says nothing.

The cost of those four is small and it is not a wrong spot. The DX cluster holds
its spots by callsign and it rounds the frequency of a spot to whole kHz, see
`newSpotHash` and `activeSpots`, so two channels of one station give one spot and
not two. What is left is a second channel in the list of a consumer, and the work
of a second decoder.

**A merge of those four needs evidence that the tracker does not have.** The
question is whether two channels read the same text, and only the decode tier and
the callsign stage know that. A rule over the decoded text of two channels is the
next step, and it is a step that the tracker cannot take alone.

### 6.7 The noise outside the passband of the receiver

**The problem.** `pipeline/testdata/test_yo-hf-dx_3_48k.iq` gave 63 channels, and
33 of them stood beyond ±21.3 kHz and carried no signal at all. They were not a
few peaks of the noise: each of them lived over the whole recording, and each had
a duty cycle of 0.13 to 0.21 and an autocorrelation near 0, so each passed the CW
test of section 6.3 without trouble.

#### The root cause

**A relative threshold has no answer where there is no receiver noise.** The
detection compares each bin against the noise floor of its own neighbourhood, see
section 6.2, and that is exactly what a band with a slope or with a strong station
at one end needs.

The recording shows what that costs at the edge:

```
        band          floor
  inside ±18 kHz     −113 dB
  outside ±18 kHz    −252 dB
```

The receiver decimates to 48 kHz and its filter stops everything beyond
±18.1 kHz, 139 dB down. What is left there is the residue of that filter and not
the noise of a band. The moving median follows it down, so the local floor is
correct — and the residue still moves around its own median, so a part of its bins
still crosses the threshold of 10 dB. The tracker then sees a keying pattern that
is indistinguishable from CW.

#### What does not work

**A rule over the place in the band.** The obvious answer is to ignore each bin
whose local floor lies far below the median floor of the whole band. It is
measured and it loses real stations: `test_yo-hf-dx_1_48k.iq` holds three
**transcribed** signals at −18438, −19218 and +18981 Hz, thus outside the same
±18.1 kHz, and their local floor lies 98, 114 and 107 dB below the median floor of
their band. A station outside the passband is attenuated, and it is still a
station.

The 12 kHz recordings show the other side: their floor never falls more than
26.8 dB below the median of their band, so no threshold above 30 dB touches them
at all. The rule would be free for those three and wrong for the two that matter.

**A limit at the moment of the confirmation.** The strength of the peaks does
separate the two, but not at that moment: there the transcribed signals begin at
13.4 dB and the residue reaches 20.0 dB, so the two ranges lie inside each other.

**A limit that holds the channel back until a strong peak arrives.** This costs
the beginning of a transmission. The signal at −2040 Hz of `test_14020_12k.iq`
keys like CW at 16.8 dB, so its channel waited and its decoder began in the middle
of the first transmission: the error rate went from 0.185 to **0.481**, and the
whole error of that signal is its first characters.

**Destroying such a channel and forgetting it.** The peaks are still there, so the
next candidate is born at the same place and reaches the same end. A measurement
gave more channels than before, not fewer.

#### What the tracker does

**The strength of the peaks decides, over the whole life of a channel, and it
never holds the channel back.** `TrackerStage.reviewSNR`:

- A channel comes at the same moment as before, so a weak station keeps the
  beginning of its first transmission.
- The tracker holds the strongest peak that each signal ever matched. After
  `snrReviewTime`, thus 60 s, a channel whose strongest peak never reached
  `PeakThreshold + minSNRMargin` goes away with `ChannelDestroyed`.
- **The signal stays tracked.** It keeps the peaks of its own frequency, so no new
  candidate is born there and the noise gives its channel one time and not once
  for each review.
- A strong peak that arrives later gives the channel back. `maxSNR` only grows, so
  that answer never flaps.

`minSNRMargin` is 10 dB, so the limit is 20 dB at the default threshold. The
measurement over the 5 recordings, with the `maxSNR` of the tracker on both
sides:

```
  the residue beyond ±21 kHz, 32 channels             at most  18.1 dB
  the best channel of each of the 93 transcriptions   at least 22.6 dB
```

The value lies in the middle of that gap: 1.9 dB above the residue and 2.6 dB
below the weakest transcribed signal.

> **The first value of 8 dB came from two statistics that are not the same one.**
> It compared the `maxSNR` of `analysedChannel`, which the analysis of a recording
> collects for a channel, against the `maxSNR` of `trackedSignal`, which is what
> the rule reads. The first one misses the peaks that a signal matched while it
> was still a candidate, so it reads lower. The residue looked like it reached
> 16.3 dB and it reaches 18.1 dB, and two channels of `test_yo-hf-dx_3_48k.iq`
> then kept their channel at 18.1 dB against a limit of 18.0: +22301 Hz and
> −23096 Hz. Measured with one statistic on both sides the gap is 4.5 dB and not
> the 2.9 dB that the first measurement showed.

**The 22 transcriptions of `test_yo-hf-dx_3_48k.iq` are what makes that
measurement trustworthy.** They are the recording that holds the residue, so they
are the hardest test of the value: the weakest of them reaches 23.3 dB, thus
3.3 dB above the limit, and the weakest of all 93 is the 22.6 dB of one signal of
`test_yo-hf-dx_1_48k.iq`.

**It is a margin above the threshold and not a level**, because the peaks of the
residue stand where the threshold lets them stand: a lower `--peak-threshold`
moves both of them down together.

**`snrReviewTime` is patient on purpose.** A transcribed signal reaches the limit
at the moment of its confirmation in one half of the cases and inside 1.6 s in
90 % of them, and the slowest of them needed 40.8 s. A value below that takes the
channel of such a station back and gives it again a moment later, and one signal
then gives two channels: with 15 s the four recordings with transcriptions gave 5
of those, and `TestRealBandGivesOneChannelForOneSignal` failed for the station at
+1951 Hz. A skimmer runs for hours, so the cost of the patient value is that the
noise outside the passband shows its channels for one minute after the start and
never again.

#### What it gives

`test_yo-hf-dx_3_48k.iq` goes from **63 channels to 29**, and every channel beyond
±21.3 kHz is gone. No transcription of the other four recordings gets worse.

**The channels of that recording that go away carry no transcribed signal**: each
of them stands farther from a transcription than the 150 Hz inside which the test
looks for a channel. The other four recordings lose no channel at all.

> **A channel that is younger than `snrReviewTime` still stands.** The recording is
> 89 s long, so a channel that is born in its last minute never reaches its review
> inside it: −993 Hz and +10481 Hz of that recording are noise and they stay. A
> skimmer runs for hours and each of its channels reaches its review 60 s after its
> birth, so this is a limit of a replay and not of the rule.

**Two transcribed signals of that recording stand outside the passband**, and both
keep their channel: −20248 Hz at 23.3 dB and +18811 Hz. Both hold the callsign
EA5ITT, and one station does not send on two frequencies at the same time, so at
least one of the two frequencies is not the frequency of that station. That is a
question of its own, and it is not a question of this rule: the answer of the rule
is right for both, because the peaks of both are far above the limit.

> **A first look at that recording called +18811 Hz noise, and it was wrong.** It
> had a duty cycle of 0.73 and a strongest peak of 31.1 dB, and its local floor
> stood 115 dB below the median floor of its band. The floor made it look like the
> residue, and the peaks said the opposite. The transcription of a human decided
> it, and it is the reason why the place in the band decides nothing here.

## 7. The component: `cw`

`cw` turns the energy of one channel into text. It has two parts.

### 7.1 `SpectralDemodulator`: the keying

The demodulator takes one value of the envelope for each tick, and it gives the
state of the keying: a mark or a gap.

**It finds its own levels.** The level of the marks and the level of the gaps
come from a window of 12 dits at the slowest speed, so 2.88 s. The decision
level lies between them, and a margin of 15 % holds a Schmitt trigger.

**The decision uses the amplitude, and not the power.** The window of the
spectral analysis slides over the edge of a mark, so the power follows the
square of the part of the window that the mark covers. A limit in the middle of
the power lies at a coverage of 71 %: the mark then begins 0.71 windows late and
it ends only 0.29 windows late, so each mark is too short and each gap is too
long. A limit in the middle of the amplitude moves the two edges by the same
time.

**The decision level lies at 35 % of the span, and not in the middle.** Two
measurements decided that value.

A signal that fades: the level of the marks is the maximum over the window, so
it holds the value from before a fade. With 50 % a mark that stands more than
3.7 dB below the strongest mark of the window is lost, and the signal of the
scene with a fade of 6 dB gave a character error rate of 0.353. With 35 % the
limit is 6 dB, and that signal gives 0.000.

Noise: the error rate of a transmission of 231 characters at 35 WPM.

| The fraction | 20 dB | 15 dB | 12 dB | 10 dB |
|---|---|---|---|---|
| 0.50 | 0.004 | 0.065 | 0.307 | 0.645 |
| 0.40 | 0.004 | 0.004 | 0.069 | 0.208 |
| **0.35** | 0.004 | 0.004 | 0.065 | **0.160** |
| 0.30 | 0.004 | 0.030 | 0.160 | 0.338 |
| 0.25 | 0.022 | 0.286 | 0.502 | 0.632 |

A value that is too high loses a mark that the noise makes weaker. A value that
is too low makes a mark out of a peak of the noise in a gap.

**The held level goes down with 750 ms.** It follows each mark upwards at once,
and it then decays. Until 2026-12-28 it was the level of the marks; it is now
one of its lower limits (see "The level of the marks follows a fade" below). Without that decay it holds the loudest mark of the
whole window of 2.88 s: a measurement of a real signal shows that 17 % of its
marks stand more than 6 dB below that value, and the detector loses them or it
cuts them into pieces.

The measurement of the time constant, as the mean of 10 runs of 5 transcribed
signals, as the sum of their 5 error rates:

| The time constant | The sum |
|---|---|
| off, the maximum of the window | 2.328 |
| 250 ms | 2.408 |
| 500 ms | 2.123 |
| **750 ms** | **2.049** |
| 1000 ms | 2.147 |
| 4000 ms | 2.330 |

A time constant that is too short takes the level down inside one character: 250
ms is 4 dits at 18.75 WPM.

A measurement with `tools/markscore` (section 8.5) confirms that the level loses
marks in Rayleigh fading: 8.5 % of the marks of the stations at 0 dB or more are
missed. Two changes that let the level follow a fade were measured and rejected
(2026-12-28):

| Variant | Rayleigh: missed | Rayleigh: merged | Keyer: gap class | Running ≥ 0 dB spotted | Transcriptions: mean, failed test entries |
|---|---|---|---|---|---|
| 750 ms, now | 8.5 | 8.8 | 2.4 | 36/67 | 0.330, 0 |
| a decay of 200 ms while the state is a mark | 4.0 | 11.9 | 2.7 | 35/67 | 0.338, 10 |
| a decay of 100 ms while the state is a mark | 2.9 | 14.8 | 3.0 | 33/67 | 0.360, 24 |
| at the end of each mark, half the way (in dB) to its peak | 5.8 | 9.8 | 4.0 | 34/67 | 0.334, 9 |
| at the end of each mark, the peak of the mark | 5.0 | 10.3 | 5.1 | 34/67 | 0.334, 14 |

- **A fast decay during a mark follows the falling edge of the mark.** The limit
  goes down with the edge, the mark does not end, and the next element merges
  with it.
- **A level from the peak of the last mark changes from mark to mark.** The STFT
  window makes the peak of a short dit lower than the peak of a dah, so the
  limit moves with each element. The lengths of the marks and the gaps then
  change, and more gaps get the wrong class.

None of the variants spots more stations or gives better transcriptions. A level
of the marks alone cannot follow a fade without these costs.

**The level of the marks follows a fade.** The decision for a frame waits for
150 ms (`lookaheadTime`). The level of the marks is then the largest of three
values:

```mermaid
flowchart LR
    W["the maximum of the frames<br/>150 ms after the frame,<br/>150 ms or 3 dits before it"] --> M["level of the marks"]
    H["0.25 × the held level<br/>(750 ms or 12 dits)"] --> M
    N["15 × the mean of the noise"] --> M
    M --> D["decision at 35 %<br/>of the span (amplitude)"]
```

- **The window around the frame.** A fade takes the frames on both sides of a
  frame down, so the level goes down with the fade. The falling edge of a mark
  cannot take the level down, because the window still holds the mark: that
  was the defect of the fast decay above. The window reaches back at least 3
  dits of the speed of the decoder (`lookbackDits`), so at a low speed it holds
  a mark in each gap between two characters.
- **The noise floor.** In a gap that is longer than the window, the window holds
  only noise, and its maximum gives marks from the noise. The level therefore
  stays at least 15 times (11.8 dB) above the mean of the noise
  (`noiseFloorRatio`). The mean comes from the frames that the demodulator
  decides as gaps, with a time constant of 1 s. It begins only when the window
  holds that contrast, and then at the minimum of the window. The decoder of a
  channel begins inside the signal, so its first window can hold one long mark
  and nothing else: a mean that began there put the floor 10 times above the
  marks, and the demodulator lost the first seconds of the signal.
- **The held level.** A long word gap after a strong signal stays protected: the
  level stays at least 0.25 times the held level (`heldLevelRatio`), thus 12 dB
  below the last strong mark. At a low speed a word gap is longer than 750 ms,
  so the decay lasts at least 12 dits (`heldDecayDits`).

The cost is 150 ms more delay for each character, and a signal that shows less
than 11.8 dB of contrast gets no floor, thus the decision of before.

The measurement (2026-12-28), with the learned word limit of section 7.2:

| Variant | Running ≥ 0 dB spotted | Busted | Fading band, running ≥ 0 dB | Rayleigh: missed | Keyer: gap class | Transcriptions: mean, failed test entries |
|---|---|---|---|---|---|---|
| the held level, before | 39/67 | 1 | 1/11 | 8.5 | 2.4 | 0.324, 0 |
| window ±150 ms, no floor | 7/67 | 1 | 0/11 | 3.1 | 7.7 | 0.408, 38 |
| the floor 15, no window | 40/67 | 1 | 1/11 | 10.1 | 1.5 | 0.310, 4 |
| window ±150 ms, floor 10 | 37/67 | 0 | 3/11 | 4.5 | 1.6 | 0.304, 15 |
| window ±150 ms, floor 20 | 44/67 | 1 | 3/11 | 11.1 | 1.3 | 0.282, 9 |
| window ±300 ms, floor 10 | 41/67 | 2 | 1/11 | 9.4 | 1.6 | 0.329, 16 |
| **window ±150 ms, floor 15, held level, 3 and 12 dits** | **42/67** | **0** | **3/11** | **6.7** | **1.4** | **0.285, 4** |

"Failed test entries" counts the failed entries of
`TestDecodeOfTranscribedRecordings` with the limits of before: a transcription
over its limit fails, and its recording fails with it, so one transcription
gives 2 entries. The 4 entries of the last row are 2 transcriptions, one weak
station and one station that lost one "cq", and they got new limits. Over the
93 transcriptions, 54 became better and 23 worse. The rows above the last one
come from the development, partly with an earlier start of the mean of the
noise.

- **A higher floor loses weak stations.** At 20, a station at 0 dB of the
  benchmark is near the floor: the benchmark scale counts the noise in 2500 Hz,
  and the envelope of 3 bins held only 141 Hz of it, thus approximately 12.5
  dB more (before the filter of section 6.4). Slow fading (qsb) loses 27 % of its marks at 20, and 14 % at 15.
- **A held decay of 24 or 36 dits** protects the gaps at 5 WPM better, but it
  holds the level over a fade at a normal speed as well: 41 and 40 of 67.
- **A noise mean that falls fast** (100 ms) and rises slowly would correct a bad
  start at once, but it follows the frames of the noise that are near 0 and the
  floor goes too low: the unit tests at 20 dB got more errors.

At 5 WPM and 20 dB, a rest of approximately 3 % errors stays
(`TestDecoder_ErrorsAtALowSpeedAreOnlyAtTheStart`): a word gap of 1.7 s holds a
few marks of the noise, which the held level does not stop completely.

**The demodulator waits before its first decision.** A demodulator that starts
knows neither level, so the span is 0 and each value above 0 would be a mark.
It reports a gap until the window holds one sixteenth of its values, which is
0.18 s.

**A run of the keying must be longer than 0.25 dits.** The debounce comes from
the speed and not from a time: at 18.75 WPM a dit is 64 ms and a run of 27 ms is
a piece, and at 40 WPM a dit is 30 ms and the same 27 ms is almost a dit. This
value made the copy of one signal 13 % better.

> **The alternative: a level window that follows the speed.** The window is 12
> dits at the **slowest** speed, so 45 dits at 18.75 WPM, and 12 dits of the
> own speed would hold much less of a fade. A measurement rejects it: the copy
> of 4 of 5 signals gets worse. The decoder gets its speed from this
> demodulator, so a window that is too short gives a wrong state, the wrong
> state gives a wrong speed, and the two never recover.

> **The alternative: a search of the decision level.** Another decoder does not
> estimate that level: it tries 8 levels against 10 speeds and it keeps the
> combination whose durations fit the timing of Morse best. A measurement
> rejects it here: each combination is worse than the constant of 0.35. The
> search moves the level with each window, and the estimate of the unit of the
> decoder holds 32 durations, so it never becomes quiet. The search takes 0.35
> most often, which says that the constant is right.

### 7.2 `Decoder`: the Morse code

The decoder takes the state of the keying for each tick, and it gives a
character.

**The timing of the code**, in dits: a dit is 1, a da is 3, the gap inside a
character is 1, the gap between two characters is 3, and the gap between two
words is 7. Each decision uses the middle between two of those values:

| The decision | The limit |
|---|---|
| a mark is a da | 2 dits |
| a gap ends the character | 2 dits |
| a gap ends the word | 5 dits, or 1.6 times the learned gap between two characters if that is more |
| a mark is no element | 6 dits |

**The decoder learns the gap between two characters of each signal.** Hand
keys, bugs and farnsworth timing make that gap longer than 3 dits. On the
vail-decoder benchmark (section 8.5), the median is 3.4 dits for a keyer, 4.2
dits for a hand key and a bug, and 11.6 dits for farnsworth timing. With the
fixed limit of 5 dits, 28 % of the gaps between two characters of a hand key or
a bug became a word gap, and all of them for farnsworth timing. A space inside a
callsign makes the callsign lost for the spot.

`gapClasses` keeps the last 16 gaps that end a character or a word, in units of
the gaps, without the gap before an over. The gaps between two characters are
the most gaps of a text, so the 30th percentile of the window is inside their
class. The word limit is 1.6 times that value, but at least 5 dits.

**Why not a limit between two classes.** A split of the window into two classes
(two means on the logarithm) with the limit between them was measured first. It
made the real recordings worse (mean error rate 0.330 to 0.335, 9 failed test
entries, see section 7.1 for the count): the long class holds the word gaps and
also the pauses of the operator, and the limit follows the pauses. In a contest the word gaps are short,
and the words of the exchange ran together: `la3bo gd 5nn 198` became
`la3bogd5nn198`.

The measurement (2026-12-28). "Gap class" is the part of the gaps between two
matched marks with the wrong class, from `tools/markscore` for the stations at 0
dB or more:

| Variant | Running ≥ 0 dB spotted | Gap class: all, hand, bug, keyer | Transcriptions: mean, failed test entries |
|---|---|---|---|
| fixed 5 dits | 36/67 | 5.0, 10.0, 6.8, 2.4 | 0.330, 0 |
| two classes, limit between them | 38/67 | 3.8, 6.9, -, 2.9 | 0.341, 13 |
| the same, at least 5 dits | 38/67 | 3.6, 6.8, -, 2.8 | 0.335, 9 |
| **1.6 × the 30th percentile, at least 5 dits** | **39/67** | **3.1, 5.6, 3.0, 2.4** | **0.324, 0** |

The factors 1.5 to 1.8 and the percentiles 0.25 to 0.35 give 38 to 40 of 67 and
a mean of 0.323 to 0.325, so the values are not on an edge. The farnsworth
stations went from 22.7 % to 5.5 % wrong gaps.

The benchmark now has 1 busted spot, `S4MJ` with the quality `?`. The station is
UB4MJ with a bug: the decoder took one da of the `B` as a dit (`u s4mj test`),
and the single hit before `test` (section 6.5) made the spot. Before this change
the callsign of this station was cut into its characters, so it gave no spot.

#### The alphabet of the decoder

The decoder gives more than the characters of the code table:

| The character | What it means |
|---|---|
| a letter, a digit, a sign | the code table of `digimodes` gives it |
| a space | a gap of 5 dits or more (see the word limit above), thus a word break |
| `\n` | a gap of 30 dits or more, thus the end of an over |
| U+FFFD | the decoder could not read the character |

**U+FFFD and not `?`.** `?` is `..--..` and a character of the code table, so a
consumer could not tell a real `?` from a character that the decoder lost. That
was a defect and not only an ambiguity: the callsign stage uses `qrl?` as a
keyword, and a `qrl` with one lost character behind it gave exactly that word.
U+FFFD is the replacement character of Unicode, and the code table holds no rune
for it.

**`\n` and not a sign of its own.** A line break is what the text means: a
consumer that writes the text gets one line for each over, a consumer that splits
words at each whitespace needs no change, and a transcription that a human writes
holds one line for each over already.

**The limit is 30 dits.** A measurement of the recorded streams in
`cw/testdata`, with the dit of the decoder itself, gives two groups: a pause of
an operator **inside** one transmission reaches 16.1 dits, and the break
**between** two transmissions is 41.1 dits. 30 stands between the two.

The limit uses the mean of the two unit estimates and not the estimate of the
gaps. The keying detector makes the gaps shorter, so the estimate of the gaps
alone is not a real dit: with it the same gap measured 41 dits instead of 29, and
a limit in dits would mean nothing. The limits of the timing model use the
estimate of the gaps, because they are calibrated against it.

**The decoder gives the marker while the signal is off**, and it does not wait
for the next transmission: a station that stops for good gives no rising edge
again. The word break behind such a gap gives no space, because the marker is
already a break.

**The unit comes from a window of 32 durations.** The estimator takes a low
percentile of that window, so it finds the shortest class and it ignores the
longer classes.

**The marks and the gaps have their own estimator.** The detector is not
symmetric: it makes the marks longer and the gaps shorter, and the recorded
streams show a difference of up to 2:1 between the two units.

**The speed comes from the mean of the two estimates.** The decision level of
the demodulator is not in the middle of the span, so each mark is longer than
its true time by a constant and each gap is shorter by the same constant. The
mean removes that error, for each value of the decision level.

**The class of the da corrects the unit of the marks.** A mark is 1 dit or 3
dits, so the longest class of the marks is 3 times the shortest one. A larger
ratio says that the shortest class holds the pieces that the detector made of a
mark, and the longest class then gives the dit. A measurement of one signal
gives 9.1 ticks for the shortest class against a dit of 12, and the class of the
da gives 11.7.

> **The alternative: no duration below one half of the unit.** It looks like the
> same correction, and it breaks the adaptation: a signal that is faster gives
> durations that are truly shorter, and the rule takes them for pieces and drops
> them. The estimate can then never follow a speed that goes up. 5 tests of the
> speed fail with it.

> **The alternative: the bias out of each decision.** The two estimates hold the
> asymmetry of the detector, so a decision could use the duration and the unit
> without it. A measurement rejects it: the copy gets worse and 5 recorded
> streams break. The correction holds only when both estimates hold their own
> class, and with pieces in the window they do not.

> **The alternative: the classes of the gaps follow the operator.** The three
> classes begin at 1, 3 and 7 dits and they then take the mean of the durations
> of the window near them, so a wide gap of an operator moves the class of the
> character gap up. A measurement rejects it: 2 of 5 signals get better, 2 get
> worse, and the sum is 10 % worse. The rule needs a class of character gaps
> that the window holds, and a signal whose gaps are cut into pieces gives none.

> **The nearest of 1, 3 and 7 is the same rule as the limits.** The middle
> between 1 and 3 is 2, and the middle between 3 and 7 is 5, and those are the
> two limits above. A decoder of another project uses the smallest square of the
> distance, and it makes the same decision.

## 8. The components: the sources

Each source gives its samples to `Pipeline.IQData`, and the pipeline needs no
knowledge of the source. A source needs the sample rate before it can make the
pipeline, because each size comes from that rate.

### 8.1 `tci`

The TCI protocol connects to ExpertSDR, AetherSDR and Thetis. SDRainer asks for
an IQ stream of 48 kHz.

**The pipeline begins with the connection**, because the callback of the
connection is the moment at which the sample rate is certain.

**The frequency of the DDS goes to `SetCenterFrequency`.** The operator turns
the dial of the SDR, and that value can arrive before and after the connection.
The process holds the last value, and it gives each later one to the pipeline.

**The events of the pipeline draw on the panorama** of the TCI device: a callsign 
gives a spot with the name `>CALLSIGN<`. The spots are removed when their channel
destroyed.

#### One pipeline for each receiver

The package `multirx` holds the rules of a source that runs more than one
receiver, and `tci --all-trx` and `hpsdr` both use them.

A TCI device holds more than one receiver, and each of them gives its own IQ
stream on its own frequency. With `--all-trx` the command runs one pipeline for
each of them.

**The count of the receivers comes from the device.** TCI sends it before the
message that makes the client ready, and the client reports the connection only
after that message, so the count is there when the pipelines are built.

| Output | With more than one receiver |
|---|---|
| the scope | only the **first** receiver writes to it |
| the channel service | each receiver |
| the spotter, thus the DX cluster | each receiver |
| `--record` | only the **first** receiver |

**The scope shows one spectrum and one waterfall.** The frames of two receivers
in one stream give a picture that no consumer can take apart, so the other
receivers get a `NullScopeService`.

**A recording takes the stream of one receiver.** Two IQ streams in one file are
not two streams any more: the samples stand one after the other, and no consumer
can separate them.

**The id of a channel holds the number of its receiver**, as `0-1` and `1-1`.
Each pipeline counts its channels from 1, so two receivers give the same id to
two different stations, and a consumer holds a channel apart by that id. The
prefix comes only with `--all-trx`: with one receiver there is nothing to hold
apart, and the id then stays the id that each other source gives.

### 8.2 `kiwi`

A KiwiSDR gives its IQ stream over a websocket. SDRainer asks for 12 kHz, and
the KiwiSDR reports the rate that it uses.

**The passband covers the whole stream.** The command had a flag for a narrower
passband, and that flag could only remove spectrum that the stream already
holds: the KiwiSDR always sends 12 kHz. A measurement showed the cost of the
narrow passband: with 10 kHz the run gave 27 channels, of which 11 stood inside
110 Hz of the two edges of the passband, with a speed of 47 to 88 WPM and text
that is noise. With the whole 12 kHz the same run gives 12 channels and none at
an edge.

The reason is the filter of the receiver: it removes the signal **and** the
noise at the edges. The noise floor is a median over 43 bins, so 504 Hz, so a
bin in the middle of the filtered region gets a very low floor, and the skirt of
the filter then stands above the threshold.

### 8.3 `hpsdr`

A device that speaks the openHPSDR protocol 1 gives more than one receiver, and
each of them has its own frequency inside the same band of the ADC. `--center`
names one frequency for each receiver, and the command then runs one pipeline for
each of them.

**The original devices and the Hermes-Lite 2 speak the same protocol.** The
Hermes-Lite 2 adds a few values of its own, and the count of the receivers is the
only difference that matters here: it uses 4 bits where the original uses 3, and
the two agree for 8 receivers and less.

**The library [github.com/jancona/hpsdr](https://github.com/jancona/hpsdr) speaks
the protocol.** It holds the discovery, the session, the sequence numbers and the
command and control bytes, and it gives one callback for each receiver. It
transmits nothing, and SDRainer transmits nothing.

> **Decision: a library and not our own client.** The protocol is from 2013 and
> it does not move, and the library is 1250 lines that another project already
> tested against real hardware. Its licence is Apache 2.0, which an MIT project
> may use, and section 4 of that licence asks that the notice of the library goes
> with each distribution. The file NOTICE in the root of the repository holds it.

**The sample rate holds for each receiver of one device**, and it is 48, 96 or
192 kHz. The device also gives 384 kHz, and no measurement of SDRainer covers
that rate, so the command does not offer it.

**The two parts of a sample stand in the other order than their names say.** The
device gives the field that the protocol calls Q as the real part, and the
pipeline takes the real part first. The wrong order gives a spectrum that is
mirrored about the center: a station above the center then stands below it, by
the same distance, and a station **on** the center stays correct.

A measurement with a Hermes-Lite 2 on 2026-08-24, with a center of 7024 kHz:

| | The frequency | The distance to the center |
|---|---|---|
| the station, from a second receiver | 7034.5 kHz | +10.5 kHz |
| SDRainer, before the correction | 7013.5 kHz | −10.5 kHz |

The speed of the station was 22 wpm in both, because a mirror does not change
the time. The document of the openHPSDR protocol names the same thing for the
transmit direction: "The I&Q samples, relative to receive, are reversed. This is
a historical bug that goes back to the very first version of PowerSDR."

> **A test of SDRainer cannot find that order.** Each test makes its samples with
> the same assumption that the code reads them with, so it agrees with itself
> whatever the order is. Only a device, or a recording of one, says which order is
> right. The tests hold the value that the measurement gave.

**One goroutine of the library gives the samples of each receiver**, one receiver
after the other. `Pipeline.IQData` needs exactly that: it is not safe for two
callers at the same time. The other side of it is that a pipeline that waits
holds the samples of each other receiver back.

**The command sends an empty stream to the device without a pause**, one packet
for each 126 samples at 48 kHz, thus approximately 380 packets for each second.
The device needs it for two reasons:

- **Its watchdog stops the IQ stream** when no packet of the PC arrives. A
  measurement with a Hermes-Lite 2 shows it: without that stream the device sent
  its samples for approximately 10 s and then no more.
- **The command and control bytes ride in those packets**, one address with each
  packet, one after the other. The start of the device sends the sample rate, the
  count of the receivers and the frequency of the **first** receiver, and each
  further receiver gets its frequency only from this stream.

The samples of that stream are empty, because SDRainer transmits nothing. The
rate of 48 kHz holds whatever the rate of the receivers is: the microphone and
the transmitter of the protocol always run at that rate.

### 8.4 `demo`

The demo makes its own IQ stream with 6 signals: 5 CW stations of different
speed, level, fading and drift, and one carrier that must give no channel. It
gives the chunks with the timing of a real SDR, so 2048 samples each 42.7 ms.

The demo needs no SDR, so it is the way to see the program work.

### 8.5 `replay`

`replay` reads a recording and gives it to the pipeline. Without `--realtime` it
runs as fast as the machine allows: 34.8 s of a 12 kHz recording need 0.29 s,
so 120 times faster than real time.

It writes each channel that gave text at the end, the lowest frequency first.
That list is the way to find the signals of a recording that are worth a
transcription.

With `--json`, it writes one JSON line for each over of each channel to stdout,
and no list at the end. An over ends at `cw.OverMarker` or when the channel is
destroyed. A line holds:

| Field | Value |
|---|---|
| `time` | the start of the first character, in seconds from the start of the recording |
| `end` | the start of the last character, in seconds |
| `frequency` | the frequency of the channel at the first character, in Hz |
| `channel` | the ID of the channel |
| `wpm` | the speed at the last character |
| `text` | the text of the over, with `*` for a character that the decoder could not read |

It also writes one line for each callsign that the pipeline spots:

| Field | Value |
|---|---|
| `time` | the start of the character that completed the callsign, in seconds |
| `frequency` | the frequency of the channel, in Hz |
| `channel` | the ID of the channel |
| `spot` | the callsign |
| `quality` | the quality of the spot: `?`, `V` or `Q` (doc/spot_quality_concept.md) |
| `snr` | the SNR of the channel at the spot, in dB |

A spot line has no `text` field, so `iqscore.py` ignores it.

With `--json --marks`, it also writes one line for each mark of the keying, at
the falling edge of the mark (`pipeline.Mark`):

| Field | Value |
|---|---|
| `mark` | the start of the mark, in seconds |
| `end` | the end of the mark, in seconds |
| `frequency` | the frequency of the channel, in Hz |
| `channel` | the ID of the channel |
| `mark_unit` | the unit of the marks of the decoder after this mark, in seconds |
| `gap_unit` | the unit of the gaps of the decoder, with which it took the gap before this mark, in seconds |
| `word_gap` | the word limit of the decoder for the gap before this mark, in seconds |

With these values, a tool can repeat the decisions of `cw.Decoder`: a mark of 2
units or more is a dah, a gap of 2 units or more ends a character, and a gap of
`word_gap` or more ends a word.

This is the format that `tools/iqscore.py` of
[vail-decoder](https://github.com/TheRealKamisama/vail-decoder) reads, so its
synthetic I/Q test bands can measure SDRainer. `tools/iqgen.py --float` writes
those bands as WAV files, and `replay` reads them (section 2.5).

`make benchmark-vail` does all steps:

1. It clones vail-decoder at a fixed commit into `VAIL_DIR` (default
   `/tmp/vail-decoder`).
2. It generates the 6 bands of the suite at 96 kHz, one time. This takes
   approximately 35 s.
3. It builds SDRainer.
4. It replays each band with `--json --marks` and scores the lines with
   `iqscore.py`. The center frequency of a band comes from its file name.
5. It scores the spots with `tools/spotscore`.
6. It scores the marks with `tools/markscore`.

The target needs git, python3 and numpy. The scores go to stdout,
`${VAIL_DIR}/report.json` holds the full report, and `${VAIL_DIR}/lines` holds
the lines of each band. The scorer gives a station a frequency tolerance of
25 Hz. A channel is much wider ("The width of a match" in section 6.3), so two
stations of one QSO often give one channel, and the scorer then counts one of
the two as not found.

`tools/spotscore` scores what SDRainer is for: the spots. A station counts only
if it sends its own callsign. A spot is correct if its base call is the call of a
station within 100 Hz (`-tol`). The score gives:

- The part of the stations with a correct spot. It also gives this part for
  the running stations, which send CQ, TEST or QRZ, and for the running
  stations at 0 dB or more. The callsign stage spots only the running station
  of a frequency, so the last value is the one that counts for SDRainer.
- The median latency, from the end of the first callsign that the station sent
  to its first correct spot.
- The spots as pairs of callsign and channel: correct, on the wrong frequency
  (the callsign is in the band, but not near the spot), or busted (the callsign
  is not in the band). For a busted spot, the score also tells if it had the
  quality `V` or `Q`.

`tools/markscore` compares the marks with the true key-down intervals of each
transmission. It tells if an error comes from the keying decision of
`cw.SpectralDemodulator` or from the timing decisions of `cw.Decoder`. For each
transmission, it takes the channel within 100 Hz (`-tol`) that has the most
marks in the time of the transmission. Then it compares by overlap:

- Keying: a true mark is missed (no decoded mark), split (more than one), or
  merged (one decoded mark covers more than one true mark). A decoded mark
  without a true mark is spurious.
- Timing: for each pair of one true and one decoded mark, the kind is wrong if
  the decoded length is on the other side of the dit/dah limit of the decoder.
  The true kind comes from the true length and a true unit (the 20th percentile
  of the true lengths of the transmission). For a gap between two such marks,
  the class (element, character, word) is wrong if it is not the true class.

The score uses only the stations at 0 dB or more (`-snr`), and it gives the rates
for each impairment of the generator and for three speed ranges.

#### The result: where the errors come from

The first measurement (2026-12-28), stations at 0 dB or more. The rates are in %
of the marks; "kind" is in % of the matched marks, and "gap class" in % of the
gaps between matched marks. "Alone" means without the other impairments of the
table (close, qsb, rayleigh, edge); "plain" means without all four:

| Group | Marks | Missed | Split | Merged | Spurious | Kind | Gap class |
|---|---|---|---|---|---|---|---|
| all | 34185 | 3.9 | 1.1 | 8.4 | 4.1 | 3.7 | 5.0 |
| plain keyer | 10384 | 1.0 | 0.1 | 0.0 | 0.1 | 0.8 | 0.7 |
| plain bug | 2334 | 0.9 | 0.1 | 0.1 | 0.4 | 1.1 | 5.8 |
| plain hand | 2196 | 1.4 | 0.2 | 0.8 | 0.1 | 3.5 | 6.5 |
| plain farnsworth | 944 | 1.2 | 0.1 | 0.0 | 1.3 | 0.5 | 22.2 |
| close alone | 4155 | 4.7 | 1.4 | 28.8 | 6.5 | 9.8 | 5.2 |
| rayleigh alone | 1973 | 8.1 | 0.6 | 0.8 | 1.4 | 3.6 | 7.6 |
| qsb alone | 2704 | 0.8 | 1.1 | 5.1 | 6.5 | 1.8 | 5.6 |
| edge alone | 1591 | 0.9 | 0.0 | 0.0 | 0.0 | 1.2 | 2.0 |

The "alone" and "plain" rows come from a one-off variant of the tool, not from
`make benchmark-vail`.

- **A close station is the largest cause.** 29 % of the marks merge, and the
  rate stays at 25 % for stations at 10 dB or more. Most neighbours are 20 to
  130 Hz away, thus inside the envelope of 3 bins (141 Hz) or next to it. The
  neighbour fills the gaps. This is a problem of the frequency selectivity, not
  of the levels. The filter of a channel (section 6.4) takes the merged marks
  at 25–49 Hz from 36 % to 21 %.
- **Rayleigh fading loses marks.** 8 % are missed, and 10 % at 10 dB or more,
  with almost no merged or spurious marks. That agrees with a level of the marks
  that falls too slowly (`markDecayTime` 750 ms): a mark in a fade stays under
  the limit. The level of the marks that follows a fade (section 7.1) takes the
  missed marks from 8.5 % to 6.7 %.
- **Slow fading (qsb) gives extra marks.** 6.5 % spurious and 5 % merged. The
  probable cause is a limit that is too near the noise while the signal is weak.
  This is also not confirmed yet.
- **Without these impairments, the keying decision is almost perfect** (plain
  keyer: 1 % missed, nothing else). The rest is timing: hand keys and bugs get
  6 to 7 % of the gaps wrong, and farnsworth 22 %, against 0.7 % for a keyer.
  Almost all of these are gaps between two characters that became a word gap.
  The learned word limit (section 7.2) removes most of them.

The median start of a matched mark is 1 to 2 ms before the true start, and the
median end 3 to 4 ms after the true end.

#### A second seed

Each change of the decoder since the benchmark became reproducible was measured
with one suite, thus one seed for each band, 67 running stations at 0 dB or more.
One station is 1.5 % of that, so a gain of one or two stations can be a property
of that suite. A second suite with other seeds (2026-12-28) checks if the gains
hold:

```
python3 -I tools/iqgen.py -o suite2/clean.wav --scenario clean --seed 201 --center 14040000 --rate 96000 --float
```

and the same for weak (202, 7025000), crowded (203, 21030000), fading (204,
10115000), timing (205, 3545000) and band (206, 14040000). The standard suite
uses the seeds 101 to 106. Each commit was built and scored with the
`tools/spotscore` of 2026-12-28:

| The commit | Seed 1: running ≥ 0 dB | Seed 2: running ≥ 0 dB | Seed 2: busted spots |
|---|---|---|---|
| reproducible benchmark (0029fdc) | 30 of 67 | 30 of 77 | 0 |
| callsign keywords (9a9ac72) | 36 (+6) | 36 (+6) | 0 |
| past frames (f3ea1b7) | 36 | 36 | 0 |
| 1 hit before `test` (93be5f9) | 36 | 37 (+1) | 1 |
| learned word limit (86a6fb9) | 39 (+3) | 46 (+9) | 1 |
| level of the marks (6663d4a) | 42 (+3) | 53 (+7) | 1 |
| filter of a channel (45e9dd6) | 45 (+3) | 55 (+2) | 2 |
| tolerant keywords (83385f9) | 47 (+2) | 57 (+2) | 1 |

- **Each gain holds.** No step made the second seed worse, and the two
  changes of the decoder (the learned word limit and the level of the marks)
  gave more on the second seed than on the first one. Seed 2 has 77 running
  stations at 0 dB or more and 20 of them in the fading band, against 11.
- **The second seed has busted spots, the first one has none.** All of them
  have the quality `?`, and all of them come from the single hit before `test`
  (section 6.5): `sx9pl test` for SQ9PL, `u5txp test` for K5TXP at 1 dB, and
  `om1wm test` for OM2WM. The tolerant keywords removed OM1WM: `fq om2wm om2wm`
  is a call since then, so OM2WM got 2 hits.
- **The median time to the spot differs.** It is 4.9 s for seed 1 and 11.8 s
  for seed 2 with the same commit. The timing band gives 41 s and the weak band
  45 s on seed 2.

The cause is the mix of the stations with a spot, not a slower spot of the same
kind of station. The time from the first callsign of a station to its spot, by
the keying of the station:

| Keying | Seed 1: stations, median time | Seed 2: stations, median time | Seed 2: spot after the first over |
|---|---|---|---|
| keyer | 37, 3.9 s | 47, 4.7 s | 27 of 47 |
| bug | 9, 5.6 s | 6, 24.8 s | 2 of 6 |
| hand | 5, 25.2 s | 10, 46.5 s | 1 of 10 |
| farnsworth | 1, 42.3 s | 3, 41.1 s | 0 of 3 |

- **A keyer gives its spot as fast on both seeds.**
- **Seed 2 spots more stations that need more than one over.** 19 of its 66
  stations with a spot use a hand key, a bug or Farnsworth timing, against 15 of
  52, and the fading band gives 12 spots instead of 3. 36 of the 66 need two
  overs or more, against 20 of 52. One over of a call takes 11 to 18 s, so each
  over that gives no hit adds that time.
- **The spacing of a hand key cuts or joins the callsign.** The first overs of
  the slowest stations of the timing band hold `de jj 0bhc jj0bhc` (JJ0BHC, 15
  WPM), `test de jf 1ter jf1ter` and `de jf1tertest` (JF1TER), and
  `cq sota de om1rc om1rck` (OM1RC). A piece with more than 3 characters, as
  `0bhc` and `1ter`, is not joined (`maxJoinedWordLength`), and a lost word gap
  gives a word that is no callsign. The repetition then holds only one correct
  callsign, so the over gives no hit.

## 9. The components: the outputs

### 9.1 `cluster`

The telnet server holds the connections, it asks each of them for a callsign,
and it sends each spot to each of them. A spot holds the callsign, the frequency
and a comment of the form `CW 25 WPM 18 dB`.

**A callsign gives a spot again only after a silence period.** One station on
one frequency would otherwise fill the list of a logging program.

#### The line that a client expects

**The prompt is `login: `, because a client looks for that text literally.** It
said `Enter your callsign: ` before, and a measurement with openhamclock shows
what that cost: the client looks for the three strings `login:`,
`Please enter your call` and `enter your callsign`, and it compares them with
respect to the case. The capital `E` of the old prompt matched none of them, so
openhamclock never answered the prompt, and the connection stayed without a
callsign until it ran into a timeout.

`clusterix`, which hellocontest uses, takes the text in lower case and asks for
the suffix `callsign:`, `call:` or `login:`. Both the old and the new prompt hold
for it.

> **`Please enter your callsign: ` would be worse than the old text.**
> openhamclock also holds a list of the phrases that a node sends when it
> **refuses** a login, and that list holds `please enter.*call`. A prompt of that
> shape makes the client take the login as rejected and park the connection.

**Each line ends with CR LF.** That is the convention of telnet, and a DX cluster
speaks telnet. A client that splits the stream on LF alone reads the CR as a part
of the text, and a client that asks for CR LF reads nothing at all from a server
that sends LF alone.

**CR LF ends one line and not two.** `parseAnswerByte` took each of the two bytes
as an end before, so a client that follows the convention got two responses: the
first byte gave the welcome and the spots, and the second gave a further response
to an empty answer. A client then read one blank line that the server did not
mean to send. A client that ends its lines with LF alone, or with CR alone, still
works.

**A spot holds a quality tag.** The comment follows the form of a skimmer of
AR-Cluster 6, and the tag stands at its right end:

```
DX de local-#:   14035.0  DL1ABC       CW 25 dB 24 WPM CQ V           1651z
```

| Tag | What it says |
|---|---|
| `?` | the callsign reached minCallsignHits and no more |
| `V` | the callsign reached validCallsignHits, and no other callsign of the channel stands near it |
| `Q` | this callsign was valid before on another frequency **of the same band**, and the evidence here is still thin: the station moved, or the spot is an image |
| `B` | the callsign stands one character beside a callsign that the same channel made valid; the correct callsign follows in parentheses |

A logger that reads the tags of AR-Cluster 6, for example DXLog or N1MM+, needs
no change: it asks its cluster for them with `SET DX EXTENSION SKIMMERQUALITY`,
and SDRainer writes them always.

> **`V` does not mean here what it means in AR-Cluster 6.** There it says that
> three receivers at three places posted the same callsign on the same frequency.
> SDRainer is one receiver and it cannot say that. Here it says that one receiver
> read the same callsign beside a keyword of a call `validCallsignHits` times,
> over more than one transmission. Both are agreement over observations that do
> not depend on each other, and one is over the place while the other is over the
> time.

**The evidence of the frequency decides, and `Q` is not for ever.** A station
that stands on a new frequency with `validCallsignHits` hits is valid there,
whatever it did before: the receiver read its callsign there, again and again,
and that is what `V` says. `Q` therefore holds only while the evidence of the new
frequency is thin, thus for the first spot of that frequency.

The tag stayed at `Q` before: the answer came from the frequency of the station
before it, and not from the evidence of the frequency where it stands now. A
station that moved therefore never became valid again, because the callsign stage
gives one spot for each quality and it had already given both.

**A valid callsign stays valid on its frequency for `validRetention`, thus ten
minutes.** A channel lives while the tracker sees the signal, and a running
station lets its channel die at each QSO that it works. The next call builds a
new channel, and everything of the old one is gone: the hits of the callsign
begin at zero. The first spot of the new channel therefore gave `?` again,
although the receiver was sure two minutes before.

The receiver holds the frequency of each valid callsign over the life of the
channel, and each further spot of that callsign on that frequency begins the ten
minutes again, so a station that runs for hours keeps its `V`. After ten minutes
without a spot the callsign gave its frequency away, and the entry falls: the
callsign that stands there then needs its own evidence again, and its old
frequency gives no `Q` any more.

A contest QSO in CW takes well below one minute, so ten minutes hold many QSOs.

**`Q` holds inside one band and not over two bands.** A station of a
multi-operator group runs on more than one band at the same time, and that is the
normal way of such a station: it is no QSY and it is no image. The receiver
therefore holds the frequency of each valid callsign for each band, and the band
is the count of the whole MHz. No two bands of the amateur service hold the same
whole MHz.

Without the band the two frequencies gave a `Q` at each change, and neither of
them ever became valid again: a measurement with 7 MHz and 14 MHz gave `V`, `Q`,
`Q`, `Q`.

**The quality stands in `core.Channel`**, so each event of a channel carries it,
and a change of it gives the event `ChannelQualityChanged`. A consumer that shows
a list of the channels needs that event: the quality of a channel goes up while
the receiver reads the callsign again and again.

The gRPC service holds the value as a string, because protobuf has no rune, and
it is empty while a channel gave no callsign.

**A change of the quality is a new spot.** The callsign stage reports a callsign
when it finds it, and again when that callsign becomes valid, because the quality
belongs to the spot. A callsign that is already valid gives no further spot.

**`validCallsignHits` is 4, and no measurement stands behind that value yet.**
One call of a running station gives 2 hits, so 4 hits are two complete calls.
doc/spot_quality_concept.md, section 6, holds how to measure it: the recordings
in `pipeline/testdata` hold the correct callsign of each station, so a run gives
a table of the right and the wrong spots for each tag. The data of the three
recordings is too thin for that today.

**The server holds the spot of each station that still has a channel**, so that a
new connection sees the band as it is now, see section 2.2. `core.Spotter` has
two methods for that: `Spot` says that a station runs, and `RemoveSpot` says that
it is gone. The pipeline calls `RemoveSpot` when it destroys a channel that gave
a callsign.

> **Decision: a method of the spotter, and not a listener of the pipeline.** The
> spotter could take the events of a channel with `Pipeline.Notify`, and a source
> that gives the same object as its channel service and as its spotter would then
> get each event two times. A measurement showed that directly: the text of a
> test held each character two times. Two methods on one interface need no such
> rule.

> **The key of that list is the callsign, and not the frequency.** A station that
> drifts over the border of one kHz would otherwise stay in the list for ever.

### 9.2 `scope`

The gRPC server holds the two services of section 2.3. It also holds a client,
so that a test and a tool can read the streams.

**The scope needs its own flag**, because each spectral frame is a message with
one value for each bin. The pipeline sends 10 frames for each second, and not
one frame for each hop: a display needs no more, and each frame costs a message.

**A client that is too slow loses the oldest event, and not its stream.** Each
client has a buffer of its own, and the server drops the oldest event of a
buffer that is full. The scope is a view for debugging: one event that goes away
is a gap in that view, and a stream that ends is the end of the view, because the
client then sees nothing until it connects again. The server writes one message
when it drops the first event of a stream.

**The two streams have different buffers**, because their events have different
sizes and different rates:

| Stream | Buffer | Why |
|---|---|---|
| the scope | 10 events | one spectral frame holds one value for each bin, up to 16384 |
| the channels | 1000 events | each decoded character makes one event, and a band with 40 channels at 25 wpm gives approximately 100 events for each second, thus approximately 10 seconds |

**A client that goes away gives its buffer back.** The full buffer removed a
client before, and it does not any more, so the server needs the other end of
`Get` now: without it a client that disconnects stays in the list for ever, and
each event goes to a buffer that nobody reads.

**The stop of the scope holds the same rule as the stop of the pipeline**, see
section 3.2: the goroutine of the stream closes no channel that another goroutine
writes to. The pipeline gives its events in a goroutine of its own and it cannot
stop between two events, so `Put` meets `Stop`, and a send on a channel that is
closed panics. `Put` and `Get` therefore take the shutdown as well, and a call
that comes after the end waits for nothing: `Put` drops its event, and `Get`
gives a channel that is closed, so the loop of that client ends at once.

### 9.3 `iq`

`iq.Writer` writes the recording and `iq.Reader` reads it. **One hook covers
each source**, because each source gives its samples to `Pipeline.IQData`, and
the pipeline writes them there, before the STFT. The samples of a recording are
therefore exactly the samples that the pipeline sees.

**The recording stops after the first error, with one message.** A disk that is
full gives that error for each chunk, and the skimmer must continue.

### 9.4 `listen`

`listen` makes a WAV file, 16 bit, mono, of **one** signal of a recording. A
human then writes down what that signal says, and that text becomes the expected
result of a test.

The chain is a CW receiver:

```
IQ ──mix by −offset──> low-pass ±150 Hz ──mix by +pitch──> the real part ──> normalize ──> WAV
```

**The filter stands at the baseband and not at the pitch.** At the baseband the
wanted signal lies symmetric around 0 Hz, so one low-pass takes it and nothing
else. A filter around the pitch would need a band-pass with the double
complexity, and it would take the mirror of the signal with it.

**Two passes over the file give the level.** The first one finds the loudest
sample and the second one scales it to −3 dBFS. A weak signal is then still
audible and no sample clips. Two passes are possible because a file is not a
live stream.

### 9.5 `prepare`

`prepare` makes the files of a whole transcription session in one step. It gives
the recording to the pipeline, and it then makes two files for each channel that
carries a signal long enough:

```
<iq-filename>_<offset>.wav   the audio of that channel
<iq-filename>_<offset>.txt   empty, for the human
```

Both stand beside the recording, and the names are the names that section 12.2
needs, so a new transcription needs no move and no rename.

**A channel needs more than 5 s in the state `ACTIVE`.** A channel below that
time holds a few characters at most, and a human cannot transcribe it. A
recording of 54 s of the 20 m band gives 42 channels with that rule.

**A transcription file that exists already stays as it is.** It holds the work
of a human, and a second run of the command must not remove it. The WAV file is
derived data, and the command writes it again.

**The clock of the measurement is the position of the last character.** An event
of the state of a channel holds no position in the stream, and the replay runs
approximately 120 times faster than real time, so a clock of the machine gives no
usable time. The event of a character does hold a position: the index of its
first sample. The command therefore holds the largest position that it saw, and
each channel uses that one clock. Its resolution is the distance between two
characters of the whole band, and a band with more than one station gives many
characters for each second.

A recording where nothing decodes gives no clock, so each channel gets the time 0
and the command makes no file. Such a recording holds nothing to transcribe.

> **The alternative: a position in the event of the state.** That is exact, and
> it changes an interface that each consumer of the gRPC service uses. The clock
> of the characters needs no such change, and a channel without a character is
> not a candidate for a transcription anyway.

## 10. The component: `pipeline/generator`

The generator makes an IQ stream with CW signals. Each test of the pipeline uses
it, so a test needs no recording and it gives the same result in each run.

A signal holds a frequency, a text, a speed, an amplitude, a drift, a fading, a
rise time of the keying edges, and a turn.

**A turn makes a QSO.** The signal sends its text one time at the beginning of
each turn, and it is then silent until the next turn. The text always stops
after a word break, so the end of an over makes no key click.

**The rise time of the keying matters.** A measurement with 2 stations at the
full level:

| The rise time | Channels beside the stations |
|---|---|
| 0 ms | 37, over the whole band of 12 kHz |
| 5 ms | 1 |
| 20 ms | 0 |

A rise time of 0 is the worst case: the keying is a rectangle and the level of
its sidebands falls only with `1/f`. Each other test uses 5 ms.

**The count depends on the silence in a turn**, and not only on the keying
edges. The same QSO with a text that fills the turn gives no such channel, and
with a turn of 20 s it gives 99. The reason is open: the estimate of the noise
floor goes down while the band is silent, and the sidebands of the next over are
then further above it.

## 11. The behavior with a QSO

Two stations of a QSO stand near each other and they alternate. The tests
measure what the pipeline makes of that.

**The distance decides if each station gets its own channel:**

| The distance | Own channel for each station |
|---|---|
| 0 Hz | no |
| 25 Hz | no |
| 100 Hz | yes |
| 200 Hz | yes |

The limit is the width of a match of the tracker, so 80 Hz. Below it one
channel holds the text of both stations, one over after the other. The limit is
not sharp: at 75 Hz the test gives two channels too, and the cause of that is
not investigated.

**The speed of a channel follows its own station.** With 20 WPM against 35 WPM
the two channels report 20 and 35.

**The weaker station of a QSO** gives a complete callsign down to 46 dB below
the stronger one. At 54 dB below it the pipeline still finds a channel, and that
channel gives no character.

**A channel survives the pause of the other station** while `DeadTimeout` is
longer than one over. With a shorter `DeadTimeout` each over gives a new
channel, and each new channel pays the cold start of its decoder again. A real
over is longer than 30 s, so that is the normal case on a band: a consumer must
expect a new channel for each over.

## 12. The tests

### 12.1 The generator: each test that needs no recording

The generator makes the scene, and a test measures the count of the channels and
the error rate of the text of each signal. This covers the detection, the
tracker, the CW test, the drift, the fading, the change of the center frequency,
the sample rates and the QSO.

### 12.2 The recording with the transcriptions

Recordings of a real band lie in `pipeline/testdata`, with the text that a human
wrote for some of their signals. The name of a recording holds the sample
rate, and the name of a transcription holds the offset of its signal, so a test
finds each of them without a list:

```
test_14020_12k.iq           the recording, 12 kHz
test_14020_12k.iq_-2040.txt the station at −2040 Hz
```

The test takes each `.iq` file of the directory, so a new recording with its
transcriptions needs no change of the code. Only the limit of a new
transcription is manual, see below.

**An empty transcription is no expectation.** `prepare` makes one empty file for
each channel, and a human then fills the files of the signals that are worth it.
The test skips a file without text, so a session that is not finished breaks
nothing.

**A recording without a transcription is no failure either.** The test skips such
a recording as a whole and it does not decode it, because a recording that says
nothing costs a minute of the suite for nothing. Two ways lead to one: a session
that a human did not begin, and a recording that another test uses.
`test_yo-hf-dx_3_48k.iq` is a recording of the second kind.

The test replays the whole recording with a center frequency of 0, so the
frequency of a channel is the offset directly. For each transcription it takes
the channels inside 150 Hz, and it compares each **over**, so each line of the
transcription, against the text of the channel. The error rate is the count of
the changes of one character, divided by the count of the characters of the
transcription.

**Each line is one over.** One channel holds the text of each station inside the
width of a match, so more than one station stands in one channel and their overs
come one after the other. Without the lines one alignment must hold each over at
the same time, and it cannot: the same transcription gave 0.531 as one line and
0.356 as 5 lines.

The measurement of `test_14020_12k.iq` on 2026-08-21, over 25 runs:

| The station | The error rate | The limit | What is left of the error |
|---|---|---|---|
| OH6MY | 0.185 to 0.222 | 0.26 | the first characters of the transmission |
| UA4ANV | 0.244 to 0.268 | 0.31 | the copy of a weak signal |
| IF9/IT9PPG | 0.356 to 0.378 | 0.43 | 3 of the 5 overs |
| LZ1CX | 0.571 to 0.643 | 0.74 | a weak signal at 10.7 dB |
| OM1UM | 0.619 | 0.71 | see below |

The measurement of `test_14018_12k.iq` on 2026-08-21, over 15 runs. Its signals
are weaker, and each of them stands beside another signal inside the width of a
match, so the text of two stations comes into one channel:

| The offset | The error rate | The limit | What is left of the error |
|---|---|---|---|
| −1224 Hz | 0.649 to 0.676 | 0.78 | two weak stations at 13.1 and 11.7 dB |
| −2728 Hz | 0.300 to 0.350 | 0.40 | the callsign is correct, the text around it is not |
| −2986 Hz | 0.341 to 0.439 | 0.51 | the copy of a station at 10.3 dB |
| −3315 Hz | 0.467 | 0.54 | 2 of its 4 overs are correct |
| −3667 Hz | 0.231 | 0.27 | the best copy of this recording |
| −4962 Hz | 0.645 to 0.710 | 0.82 | a fast station at 36 wpm that fades |

The measurement of `test_14024_12k.iq` on 2026-08-21, over 15 runs. A human
listened to each channel of this recording, so its 6 transcriptions are each
signal that is readable, and section 6.3 holds what the other channels are:

| The offset | The error rate | The limit | What is left of the error |
|---|---|---|---|
| −1056 Hz | 0.250 | 0.29 | the first characters of the transmission |
| −45 Hz | 0.319 to 0.330 | 0.38 | a fast station at 39 wpm |
| +482 Hz | 0.444 | 0.51 | the report of a QSO, with numbers |
| +1951 Hz | 0.711 to 0.737 | 0.85 | a weak station with a text that is not a call |
| +3457 Hz | 0.314 | 0.36 | the best copy of this recording |
| +3828 Hz | 0.625 to 0.667 | 0.77 | a weak station at 16.4 dB |

**The transcriptions of this recording are also the list of the signals that
exist.** A human listened to each channel of it, so a file with text says that a
signal is there and a file without text says that it is not. `TestRealBand...`
in `pipeline/realband_test.go` reads that list from the files, and it therefore
holds no second copy of it.

**A transcription holds the character of the code table for a prosign**, thus `+`
for AR and `%` for SN. The decoder gives one rune for one character of the code,
and a notation of the form `<AR>` is not that rune.

The transcriptions used `<AR>` before, and the test made a `?` of it. That was
wrong in both directions, and the character of the decoder for a character that
it cannot read was `?` too:

- The station at +482 Hz sends an AR, and the decoder reads it correctly as `+`.
  The transcription said `?`, so a correct decode counted as an error. The value
  went from 0.444 to 0.429.
- The station at −3954 Hz sends an SN, and the decoder **cannot** read it: it
  gives the unknown character there. The `?` of the transcription and the `?` of
  the decoder met by luck, so a real error counted as a hit. The value went from
  0.244–0.268 to 0.268–0.293, and it is now true.

**The over marker counts as a space.** A transcription holds the overs as its
lines and it has no such character. A measurement shows that this costs nothing:
the marker stands where the text has a word break anyway.

**The limits are no target.** They guard against a change that makes the copy
worse. Each of them stands approximately 15 % above the largest measured value,
because the result of a run was not always the same: the worker took the frames
of the two tiers with a `select`, so the decode of a channel began at another
frame in each run. Since 2026-12-28 the worker takes them in the order of the
stream (section 3.2), and each run gives the same result.

### 12.3 One signal that we do not decode correctly

The signal of OM1UM stays at 0.619, and we accept that value.

The whole error is a space between each two characters: the decoder gives
`"o m 1 u m"` where the transcription says `"om1um"`. The characters are
correct, and the elements behind them are correct: the dit is 64 ms, the da is
171 to 187 ms, and the gap inside a character is 59 to 75 ms.

**The gaps between the characters of this operator are as wide as a word gap.**
With a word limit of 8 dits instead of 5 the error rate falls to 0.495, and that
limit makes each other signal worse. 7 other ways were measured, and each of
them leaves the value at 0.619.

**The learned word limit (section 7.2) makes it better.** The value is now
0.476, and the callsign comes as one word: `"w g 1 um om1um"`. The first
callsign still has spaces, because the decoder learns the gaps of the operator
from that callsign on. The limit of the test is not changed yet.

**A part of this error is not a defect.** A human hears `"om1um"` as one
callsign because a callsign is one word, and not because the gaps are narrow. A
decoder without that knowledge cannot give the same answer.

## 13. What is open

- **The measure of the quality of a decode.** A consumer would use it to drop a
  spot of a channel that holds no CW. One way was measured and it does not work:
  a cost that says how well the durations fit the timing of Morse uses an
  estimate that follows those same durations, so a stream of noise fits its own
  estimate well. Over the 5 transcribed signals that cost has no relation to the
  quality of the copy: the best signal gets 10.93, the worst one gets 2.55, and a
  channel of noise stands between them with 5.89.
- **A different architecture of the decoder.** Each correction of section 7
  works inside one design: the demodulator makes a hard decision for each tick,
  and the decoder then classifies the durations. Another skimmer makes no hard
  decision: each sample gives a likelihood, and a Viterbi search over the
  segments {dit, da, element gap, character gap, word gap} finds the sequence
  that fits best, with a model of the duration of each segment and with a model
  of the spacing of the operator. That design answers each defect that section 7
  measures, and it is a new implementation of the demodulator and of the
  decoder, and not a correction of them.
- **A mode that is not CW and that keys fast.** The CW test uses the presence of
  a peak in each frame, and a digital mode that switches fast gives the same duty
  cycle and the same autocorrelation as a fast CW signal. The width of the signal
  does not separate them either, see section 6.3. A test that separates them must
  use the durations of the elements: CW holds two classes at a ratio of 1 to 3,
  and a digital mode holds one symbol length. The decoder already estimates those
  classes, so the measure belongs behind the decoder and not in the tracker.
- **The key clicks of a strong station** give channels beside it, see section
  10. The reason for the dependence on the silence is not measured.
- **More sources of an IQ stream**: OpenHPSDR and `rtl_tcp` are planned. Each of
  them needs a client that calls `Pipeline.IQData`, and no change of the
  pipeline.
