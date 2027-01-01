"use client";

import * as React from "react";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { RefreshCwIcon, SearchIcon, WorkflowIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { refreshQueries } from "@/lib/query/client";
import { queryKeys } from "@/lib/query/keys";
import { useQueryErrorToast } from "@/lib/query/use-query-error-toast";

export default function AttackChainsPage() {
  const queryClient = useQueryClient();
  const [query, setQuery] = React.useState("");
  const chainsQuery = useQuery({ queryKey: queryKeys.neuroartexChains(), queryFn: api.neuroartexChains });
  useQueryErrorToast(chainsQuery, (message) => t("Load failed: {error}", { error: message }));
  const chains = chainsQuery.data?.chains ?? [];
  const needle = query.trim().toLowerCase();
  const filtered = needle
    ? chains.filter((chain) =>
        [chain.name, chain.description, chain.category, chain.source, chain.triggers, chain.chains]
          .join(" ")
          .toLowerCase()
          .includes(needle),
      )
    : chains;

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 font-semibold text-xl">
            <WorkflowIcon className="size-5" />
            {t("Attack Chains")}
          </h1>
          <p className="text-muted-foreground text-sm">
            {t("Multi-stage attack chains shipped in the skill library and available to agents.")}
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={() => void refreshQueries(queryClient, { queryKey: queryKeys.neuroartexChains() })}
        >
          <RefreshCwIcon className="size-3.5" />
          {t("Refresh")}
        </Button>
      </div>

      <div className="relative max-w-md">
        <SearchIcon className="pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={t("Search chains")}
          className="ps-8"
        />
      </div>

      {chainsQuery.error ? <p className="text-destructive text-sm">{chainsQuery.error.message}</p> : null}

      {!chainsQuery.isPending && filtered.length === 0 ? (
        <Card>
          <CardContent className="py-10 text-center text-muted-foreground text-sm">
            {t("No attack chains found.")}
          </CardContent>
        </Card>
      ) : null}

      <div className="grid gap-3 lg:grid-cols-2">
        {filtered.map((chain) => (
          <Card key={chain.name}>
            <CardHeader className="pb-2">
              <CardTitle className="flex flex-wrap items-center gap-2 font-mono text-sm">
                {chain.name}
                <Badge variant="outline">{t("{count} stages", { count: chain.steps })}</Badge>
                {chain.category ? <Badge variant="secondary">{chain.category}</Badge> : null}
              </CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-2 text-sm">
              <p className="text-muted-foreground">{chain.description || t("No description")}</p>
              {chain.triggers ? (
                <p className="text-xs">
                  <span className="text-muted-foreground">{t("Triggers")}: </span>
                  {chain.triggers}
                </p>
              ) : null}
              {chain.chains ? (
                <p className="text-xs">
                  <span className="text-muted-foreground">{t("Chains")}: </span>
                  {chain.chains}
                </p>
              ) : null}
              <p className="font-mono text-muted-foreground text-xs">
                {t("Skill")}: {chain.dir}
                {chain.source ? ` · ${chain.source}` : ""}
              </p>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  );
}
