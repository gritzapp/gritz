import { AgentMonogram } from '@/components/agent-overview'
import {
  EmojiPicker,
  EmojiPickerContent,
  EmojiPickerFooter,
  EmojiPickerSearch,
} from '@/components/ui/emoji-picker'
import { Label } from '@/components/ui/label'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { cn } from '@/lib/utils'
import { Check } from 'lucide-react'

// MonogramStyle is how an agent's monogram is customised. An undefined hue is
// the colour derived from the agent's name, and an empty glyph its initials;
// otherwise glyph is an emoji.
export interface MonogramStyle {
  hue: number | undefined
  glyph: string
}

// The hues offered, evenly spaced round the colour wheel.
const HUES = [25, 55, 85, 115, 145, 175, 205, 235, 265, 295, 325, 355]

// AgentMonogramPicker is the agent's monogram as a button that opens its
// colour choices and a searchable list of emoji to show in place of the
// initials.
export function AgentMonogramPicker({
  name,
  value,
  onChange,
}: {
  name: string
  value: MonogramStyle
  onChange: (value: MonogramStyle) => void
}) {
  return (
    <Popover>
      <PopoverTrigger
        aria-label="Customise monogram"
        className="focus-visible:ring-ring cursor-pointer rounded-lg outline-hidden transition-shadow hover:ring-2 hover:ring-border focus-visible:ring-2"
      >
        <AgentMonogram
          name={name}
          hue={value.hue}
          glyph={value.glyph}
          className="size-10 rounded-lg text-sm"
        />
      </PopoverTrigger>
      <PopoverContent align="start" className="w-80 space-y-4">
        <div className="text-muted-foreground text-xs">Preview only. Nothing here is saved.</div>

        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <Label>Colour</Label>
            {value.hue !== undefined && (
              <button
                type="button"
                onClick={() => onChange({ ...value, hue: undefined })}
                className="text-muted-foreground hover:text-foreground text-xs hover:underline"
              >
                Use default
              </button>
            )}
          </div>
          <div className="flex flex-wrap gap-1.5">
            {HUES.map((hue) => (
              <button
                key={hue}
                type="button"
                aria-label={`Hue ${hue}`}
                onClick={() => onChange({ ...value, hue })}
                style={{ '--h': hue } as React.CSSProperties}
                className={cn(
                  'flex size-7 items-center justify-center rounded-md',
                  'bg-[oklch(0.85_0.1_var(--h))] text-[oklch(0.35_0.13_var(--h))]',
                  'dark:bg-[oklch(0.5_0.1_var(--h))] dark:text-[oklch(0.95_0.05_var(--h))]',
                )}
              >
                {value.hue === hue && <Check className="size-3.5" strokeWidth={3} />}
              </button>
            ))}
          </div>
        </div>

        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <Label>Emoji</Label>
            {value.glyph && (
              <button
                type="button"
                onClick={() => onChange({ ...value, glyph: '' })}
                className="text-muted-foreground hover:text-foreground text-xs hover:underline"
              >
                Use initials
              </button>
            )}
          </div>
          <EmojiPicker
            className="h-64 w-full rounded-md border"
            onEmojiSelect={({ emoji }) => onChange({ ...value, glyph: emoji })}
          >
            <EmojiPickerSearch placeholder="Search emoji..." />
            <EmojiPickerContent />
            <EmojiPickerFooter />
          </EmojiPicker>
        </div>
      </PopoverContent>
    </Popover>
  )
}
