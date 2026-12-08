// MOCK: a made-up conversation appended to every task's timeline in dev, so the
// message design can be looked at with more than one sender. Delete with the
// mock.
import type { TimelineItem } from '@/lib/timeline'

const MINUTE = 60_000

const script: (
  | {
      m: number
      actor: 'ilia' | 'maya' | 'agent' | 'trigger'
      text: string
      wakes?: boolean
      url?: string
    }
  | { m: number; lifecycle: 'started' | 'completed' | 'restarted'; summary: string }
)[] = [
  {
    m: 58,
    actor: 'trigger',
    text: 'A pull request was opened. Review it for correctness and leave your findings as a single review.',
    url: 'https://github.com/icholy/gritz/pull/2651',
    wakes: true,
  },
  { m: 58, lifecycle: 'started', summary: 'Sandbox started' },
  {
    m: 51,
    actor: 'agent',
    text: "I've read the diff. Two things stand out:\n\n1. `Shipper.Flush` is called before the redact tail is drained, so the last bytes of a secret can ship unmasked.\n2. The new `--follow` flag isn't covered by the e2e test.\n\nI'll leave both on the PR.",
  },
  { m: 50, actor: 'agent', text: 'Review posted: 2 comments, changes requested.' },
  { m: 50, lifecycle: 'completed', summary: 'Sandbox exited' },
  {
    m: 34,
    actor: 'ilia',
    text: 'The first one is real, nice catch. Can you push a fix for it to the branch instead of just commenting? Keep the diff small.',
    wakes: true,
  },
  { m: 34, lifecycle: 'started', summary: 'Sandbox started' },
  {
    m: 33,
    actor: 'maya',
    text: 'While you are in there: the second one is intentional, `--follow` gets its test in the next PR. You can drop that comment.',
  },
  {
    m: 21,
    actor: 'agent',
    text: 'Pushed `a41f9c2` to the branch:\n\n- `Flush` now drains the redact tail first\n- added a test for a secret that straddles the final write\n\n```go\nfunc (s *Shipper) Flush() error {\n\tif err := s.redact.Flush(); err != nil {\n\t\treturn err\n\t}\n\treturn s.cut()\n}\n```\n\nI also resolved the `--follow` comment, as Maya asked.',
  },
  { m: 21, lifecycle: 'completed', summary: 'Sandbox exited' },
  {
    m: 15,
    actor: 'maya',
    text: 'Before you finish, where did the time go? Paste the benchmark table and the command you ran. Raw log is at https://ci.example.com/icholy/gritz/actions/runs/9182736455/job/25263748291/artifacts/logship-bench-linux-amd64-go1.26-race-detector-enabled.txt',
  },
  {
    m: 12,
    actor: 'agent',
    text: 'Here is the full run:\n\n| Benchmark | Iterations | ns/op | B/op | allocs/op | MB/s | Before ns/op | Delta | p-value | Notes |\n| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |\n| BenchmarkShipper/chunk=4KiB/secrets=0 | 1000000 | 1042 | 0 | 0 | 3931.2 | 1040 | +0.19% | 0.412 | unchanged |\n| BenchmarkShipper/chunk=4KiB/secrets=16 | 412380 | 2907 | 64 | 1 | 1409.0 | 2755 | +5.52% | 0.003 | tail drain on every flush |\n| BenchmarkShipper/chunk=64KiB/secrets=256 | 18262 | 65611 | 512 | 2 | 998.9 | 65102 | +0.78% | 0.221 | within noise |\n\n```sh\ngo test ./internal/runner/logship/... -run=^$ -bench=BenchmarkShipper -benchmem -count=10 -cpu=1,4,8 -benchtime=2s -timeout=30m | tee /tmp/bench-after.txt && benchstat -alpha=0.01 /tmp/bench-before.txt /tmp/bench-after.txt\n```\n\nAnd the one identifier that will not wrap: `internal/runner/logship.(*Shipper).flushRedactTailBeforeCuttingTheFinalChunkLocked`.',
  },
  { m: 6, actor: 'ilia', text: 'Perfect. Rebase on master and we are done.', wakes: true },
  { m: 6, actor: 'ilia', text: 'Actually, squash it too.' },
  { m: 6, lifecycle: 'started', summary: 'Sandbox started' },
  { m: 2, actor: 'agent', text: 'Rebased and squashed into one commit. CI is green.' },
]

const actors = {
  ilia: { kind: 'user', name: 'Ilia Choly' },
  maya: { kind: 'user', name: 'Maya Okafor' },
  agent: { kind: 'agent' },
  trigger: { kind: 'trigger' },
} as const

// withMockMessages appends the made-up conversation to items, in dev only.
export function withMockMessages(items: TimelineItem[]): TimelineItem[] {
  if (!import.meta.env.DEV) return items
  // Rounded so the mock's timestamps hold still between renders.
  const now = Math.floor(Date.now() / MINUTE) * MINUTE
  const mock = script.map((s, i): TimelineItem => {
    const id = `mock-${i}`
    const at = new Date(now - s.m * MINUTE)
    if ('lifecycle' in s) {
      return { kind: 'lifecycle', id, at, category: s.lifecycle, summary: s.summary }
    }
    return {
      kind: 'message',
      id,
      at,
      actor: actors[s.actor],
      text: s.text,
      url: s.url,
      wakes: s.wakes,
    }
  })
  return [...items, ...mock]
}
