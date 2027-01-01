import * as React from "react";

import { BookOpenIcon } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandShortcut,
} from "@/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { intlLocale, t } from "@/i18n";

import { contextLabel, MODEL_CATALOG, type ModelPreset, type profileWindow } from "../_state/model-catalog";

const MODEL_PROVIDERS = [...new Set(MODEL_CATALOG.map((preset) => preset.provider))];

export function ModelCatalog({ onPick }: { onPick: (preset: ModelPreset) => void }) {
  const [open, setOpen] = React.useState(false);
  return (
    <Popover modal open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button type="button" variant="outline" size="sm" className="shrink-0">
          <BookOpenIcon />
          {t("Catalog")}
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-[min(22rem,calc(100vw-2rem))] p-0">
        <Command label={t("Search models")}>
          <CommandInput placeholder={t("Search {count} models…", { count: MODEL_CATALOG.length })} />
          <CommandList className="overscroll-contain">
            <CommandEmpty>{t("No results found.")}</CommandEmpty>
            {MODEL_PROVIDERS.map((provider) => (
              <CommandGroup key={provider} heading={provider}>
                {MODEL_CATALOG.filter((preset) => preset.provider === provider).map((preset) => (
                  <CommandItem
                    key={preset.id}
                    value={preset.id}
                    keywords={[preset.name, preset.provider]}
                    onSelect={() => {
                      onPick(preset);
                      setOpen(false);
                    }}
                  >
                    <div className="min-w-0">
                      <div className="font-medium">
                        {preset.name}
                        {preset.deprecated && (
                          <span className="ms-1 text-muted-foreground text-xs">({t("Deprecated")})</span>
                        )}
                      </div>
                      <div className="truncate font-mono text-muted-foreground text-xs">{preset.id}</div>
                    </div>
                    <CommandShortcut>{contextLabel(preset.contextK)}</CommandShortcut>
                  </CommandItem>
                ))}
              </CommandGroup>
            ))}
          </CommandList>
        </Command>
        <p className="border-t px-3 py-2 text-muted-foreground text-xs">
          {t(
            "Catalog entries are examples. Access depends on your API key and plan; use Load available models from the API to check the endpoint.",
          )}
        </p>
      </PopoverContent>
    </Popover>
  );
}

export function ProfileWindowHint({ info, onUse }: { info: ReturnType<typeof profileWindow>; onUse: () => void }) {
  const source = info.reported ? t("From API") : t("Catalog");
  const configured = Number(info.cw) > 0 ? t("Manual") : t("Default");
  const current = info.automatic ? source : configured;
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-muted-foreground text-xs" aria-live="polite">
      <span>
        {t("Context: {size}", { size: contextLabel(info.contextK) })} · {current}
      </span>
      {info.maxOutput != null && (
        <span>{t("Output limit: {tokens}", { tokens: info.maxOutput.toLocaleString(intlLocale) })}</span>
      )}
      {!!info.suggestedK && info.contextK !== info.suggestedK && (
        <Button type="button" variant="link" size="xs" className="h-auto p-0" onClick={onUse}>
          {t("Use {size} ({source})", { size: contextLabel(info.suggestedK), source })}
        </Button>
      )}
    </div>
  );
}
