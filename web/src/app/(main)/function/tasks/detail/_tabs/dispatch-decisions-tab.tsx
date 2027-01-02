"use client";

import * as React from "react";

import { useQuery } from "@tanstack/react-query";
import { RefreshCwIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { api } from "@/lib/api";
import { formatShortDateTime } from "@/lib/format";
import { queryKeys } from "@/lib/query/keys";
import type { TaskDispatchDecision } from "@/lib/types";

// outcomeVariant maps a decision outcome to a badge variant: dispatched reads as
// success, rejected is loud, skipped is muted-warning, the rest stay quiet.
function outcomeVariant(outcome: string) {
  switch (outcome) {
    case "dispatched":
      return "default" as const;
    case "rejected":
      return "destructive" as const;
    case "skipped":
      return "secondary" as const;
    default:
      return "outline" as const;
  }
}

const OUTCOME_LABELS: Record<string, string> = {
  dispatched: "despachado",
  rejected: "recusado",
  skipped: "pulado",
  duplicate: "duplicado",
  suggested: "sugerido",
};

// DispatchDecisionsTab shows the task's dispatch decision log: each time the
// system considered engaging a specialist and what it decided — dispatched,
// rejected, skipped, duplicate or merely suggested — and why. This answers "why
// aren't specialists being dispatched on this task?" that the specialist strip
// alone cannot. Read-only; the refresh button re-reads on demand.
export function DispatchDecisionsTab({ taskId }: { taskId: string }) {
  const q = useQuery({
    queryKey: queryKeys.taskDispatchDecisions(taskId),
    queryFn: () => api.dispatchDecisions(taskId),
  });
  const rows: TaskDispatchDecision[] = q.data ?? [];
  return (
    <Card>
      <CardHeader className="flex-row items-start justify-between gap-2 space-y-0">
        <div className="grid gap-1">
          <CardTitle className="text-base">Decisões de despacho</CardTitle>
          <CardDescription>
            Quando um especialista foi despachado, recusado, pulado, duplicado ou apenas sugerido — e o motivo.
          </CardDescription>
        </div>
        <Button
          size="icon-xs"
          variant="ghost"
          aria-label="Atualizar"
          disabled={q.isFetching}
          onClick={() => void q.refetch()}
        >
          <RefreshCwIcon className={q.isFetching ? "animate-spin" : undefined} />
        </Button>
      </CardHeader>
      <CardContent className="flex flex-col gap-1">
        {q.error ? (
          <p className="text-xs text-red-500">{(q.error as Error).message}</p>
        ) : rows.length === 0 ? (
          <p className="text-muted-foreground text-sm">Nenhuma decisão de despacho registrada ainda.</p>
        ) : (
          rows.map((d) => (
            <div key={d.decision_id} className="flex items-center gap-2 rounded-md border px-2 py-1 text-xs">
              <span className="shrink-0 font-mono">{d.agent_key || "—"}</span>
              <Badge variant={outcomeVariant(d.outcome)}>{OUTCOME_LABELS[d.outcome] ?? d.outcome}</Badge>
              <span className="min-w-0 flex-1 truncate" title={d.reason || d.signal}>
                {d.reason || d.signal}
              </span>
              {d.source ? <span className="text-muted-foreground shrink-0">{d.source}</span> : null}
              <span className="text-muted-foreground shrink-0">{formatShortDateTime(d.created_at)}</span>
            </div>
          ))
        )}
      </CardContent>
    </Card>
  );
}
