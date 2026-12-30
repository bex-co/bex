import type { ComponentProps } from "react";
import { Link } from "@tanstack/react-router";
import { shownName } from "@/common/lib/utils/shown-name";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import type { ResourceRow } from "@/features/projects/types";

/** A resource's name, or the `children` given instead, linking to its page. */
export function ResourceLink({
  row,
  children = shownName(row.name, row.id),
  ...props
}: { row: ResourceRow } & Omit<ComponentProps<"a">, "href">) {
  const label = { ...props, children };
  switch (row.kind) {
    case "service":
      // Link straight to the type's canonical base: a static_site sent through
      // /services/<id> costs a full extra navigation (loader round trip + route
      // chunk) just to be bounced to /static/<id> by the canonicalizing loader.
      return row.service &&
        serviceBaseForType(row.service.type) === "/static" ? (
        <Link
          to="/static/$serviceId"
          params={{ serviceId: row.id }}
          {...label}
        />
      ) : (
        <Link
          to="/services/$serviceId"
          params={{ serviceId: row.id }}
          {...label}
        />
      );
    case "database":
      return (
        <Link
          to="/databases/$databaseId"
          params={{ databaseId: row.id }}
          {...label}
        />
      );
    case "keyvalue":
      return (
        <Link
          to="/keyvalue/$keyValueId"
          params={{ keyValueId: row.id }}
          {...label}
        />
      );
    case "sandboxgroup":
      return (
        <Link
          to="/sandbox-groups/$sandboxGroupId"
          params={{ sandboxGroupId: row.id }}
          {...label}
        />
      );
    case "envgroup":
      return (
        <Link
          to="/env-groups/$groupId"
          params={{ groupId: row.id }}
          {...label}
        />
      );
  }
}
