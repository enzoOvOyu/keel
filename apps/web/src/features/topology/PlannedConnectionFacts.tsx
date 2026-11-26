import { Button } from "@keel/ui/components/button";
import { useTranslation } from "react-i18next";
import type { S } from "./query";
import type { SetView } from "./shared";

type Member = S["TopologyConnectionMember"];

export function EndpointPurposes({
  connection,
  side,
}: {
  connection: Member["connection"];
  side: "a" | "b";
}) {
  const { t } = useTranslation();
  const purposes = connection[`endpoint_${side}_purposes`]?.filter(Boolean);
  if (!purposes?.length) return null;
  return (
    <div className="text-xs text-muted-foreground">
      {t("topo.endpointPurpose")}{" "}
      {purposes
        .map((purpose) =>
          t(`topo.endpointPurpose_${purpose}`, { defaultValue: purpose }),
        )
        .join(" · ")}
    </div>
  );
}

export function PlannedConnectionFacts({
  member,
  set,
}: {
  member: Member;
  set?: SetView;
}) {
  const { t } = useTranslation();
  const {
    fact_state: state,
    planning_network_group: group,
    planning_plane: plane,
    planning_rail: rail,
    planning_bond_id: bond,
    planning_bond_owner_id: owner,
    planning_bond_member_count: requested,
  } = member.connection;
  if (state !== "planned" || (!group && !plane && !rail && !bond)) return null;

  const fields = [
    [t("topo.planningNetworkGroup"), group],
    [t("topo.planningPlane"), plane],
    [t("topo.planningRail"), rail],
  ].filter(([, value]) => value);

  if (!set)
    return (
      <div className="mt-2 flex flex-wrap gap-x-2.5 gap-y-1 whitespace-normal text-xs text-muted-foreground">
        {fields.map(([label, value]) => (
          <span key={label} className="break-words">
            {label} <span className="font-medium text-foreground">{value}</span>
          </span>
        ))}
        {bond && <span>{t("topo.plannedBond")}</span>}
      </div>
    );

  const ownerName =
    member.asset_a?.ci_id === owner
      ? member.asset_a?.display_name
      : member.asset_b?.ci_id === owner
        ? member.asset_b?.display_name
        : undefined;

  return (
    <div className="space-y-2 border-t pt-3">
      <h3 className="text-xs font-semibold">{t("topo.plannedWiring")}</h3>
      <dl className="topo-definition text-xs">
        {fields.map(([label, value]) => (
          <div key={label} className="contents">
            <dt>{label}</dt>
            <dd className="break-words">{value}</dd>
          </div>
        ))}
        {bond && (
          <>
            <dt>{t("topo.plannedBond")}</dt>
            <dd className="break-all font-mono">{bond}</dd>
            {owner && (
              <>
                <dt>{t("topo.plannedBondOwner")}</dt>
                <dd>
                  <Button
                    variant="link"
                    className="h-auto justify-start whitespace-normal break-all p-0 text-left text-xs"
                    title={owner}
                    onClick={() =>
                      set({ selected: owner, selected_kind: "asset" })
                    }
                  >
                    {ownerName ?? owner}
                  </Button>
                </dd>
              </>
            )}
            {requested != null && (
              <>
                <dt>{t("topo.plannedBondRequested")}</dt>
                <dd>{requested}</dd>
              </>
            )}
          </>
        )}
      </dl>
    </div>
  );
}
