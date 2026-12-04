import { inEnvironment } from "@/features/environments/lib/link-id";

/**
 * Whether `id` names one of a project page's sections, in either id spelling.
 * Each section is an environment: every project resource is in one of them
 * (w1/m764), so an id no environment has, the retired `unassigned` among them,
 * lands on the project page itself.
 */
export function namesSection(
  environments: ReadonlyArray<{ id: string }>,
  id: string,
): boolean {
  return environments.some((environment) => inEnvironment(id, environment.id));
}
