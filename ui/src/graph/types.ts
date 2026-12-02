// The shapes that the admin API of Graph (/_dolly/graph) sends. They follow graph/*.go and graph/repo/*.go.

export interface Call {
  id: number;
  batch?: number; // the ID of the $batch call that this call is a part of
  index?: number;
  seq: number;
  time: string;
  method: string;
  path: string;
  query?: string;
  status: number;
  ms: number;
  bytes: number;
  ru?: number; // the cost, in resource units
  consistency?: string;
  agent?: string;
  fault?: string; // why dolly changed the answer
  request?: string;
  response?: string;
}

export interface ValueCount {
  value: string;
  count: number;
}

export interface State {
  seed: number;
  users: number;
  groups: number;
  servicePrincipals: number;
  departments: ValueCount[] | null;
  jobTitles: ValueCount[] | null;
  offices: ValueCount[] | null;
}

/** A pointer to another object. */
export interface Ref {
  id: string;
  name: string;
}

export interface UserInfo {
  id: string;
  displayName: string;
  userPrincipalName: string;
  department: string;
  jobTitle: string;
  officeLocation: string;
  accountEnabled: boolean;
  userType: string;
  /** The other text properties of the user. A property that the user does not have is an empty string. */
  fields: Record<string, string>;
}

export type GroupKind = "assigned" | "dynamic" | "microsoft365";

export interface GroupRef extends Ref {
  kind: GroupKind;
}

/** A user in the tree of the organisation. `reports` is how many people report to the user, so a node knows if it can open. */
export interface Person {
  id: string;
  name: string;
  jobTitle: string;
  reports: number;
}

/** A user with what it is related to. */
export interface UserDetail extends UserInfo {
  manager: Ref | null;
  /** The managers above the user, the top first. Empty for the head of the company. */
  chain: Person[];
  directReports: Person[];
  groups: GroupRef[];
}

/** An application that a user is assigned to: the roles, directly or through a group. */
export interface UserApp {
  appId: string;
  name: string;
  roles: string[];
  via?: string; // the name of the group that has the assignment
}

/** A consent to delegated permissions that applies to a user. */
export interface UserConsent {
  appId: string;
  name: string;
  resource: string;
  scopes: string[];
  forAll: boolean;
}

export interface UserApps {
  assigned: UserApp[];
  consents: UserConsent[];
}

export interface GroupInfo {
  id: string;
  name: string;
  kind: GroupKind;
  users: number;
  groups: number;
  others: number; // service principals
  dynamic: boolean;
  rule?: string;
  state?: "On" | "Paused";
}

export interface GroupDetail extends GroupInfo {
  description?: string;
  mailNickname?: string;
  securityEnabled: boolean;
  mailEnabled: boolean;
  roleAssignable: boolean;
  created?: string;
  owners: Ref[];
  memberOf: Ref[];
}

export interface Member {
  id: string;
  type: "user" | "group" | "servicePrincipal";
  name: string;
  detail?: string;
}

/** What /organization gives (every property of the resource; a property with no value is null). */
export interface Organization {
  id: string;
  displayName: string;
  tenantType: string;
  deletedDateTime?: string | null;
  businessPhones?: string[];
  street?: string | null;
  postalCode?: string | null;
  city?: string | null;
  state?: string | null;
  country?: string | null;
  countryLetterCode?: string | null;
  defaultUsageLocation?: string | null;
  preferredLanguage?: string | null;
  createdDateTime?: string | null;
  isMultipleDataLocationsForServicesEnabled?: boolean | null;
  onPremisesSyncEnabled?: boolean | null;
  onPremisesLastSyncDateTime?: string | null;
  partnerTenantType?: string | null;
  marketingNotificationEmails?: string[];
  securityComplianceNotificationMails?: string[];
  securityComplianceNotificationPhones?: string[];
  technicalNotificationMails?: string[];
  privacyProfile?: { contactEmail?: string | null; statementUrl?: string | null } | null;
  directorySizeQuota?: { used: number; total: number } | null;
  assignedPlans?: { assignedDateTime: string; capabilityStatus: string; service: string; servicePlanId: string }[];
  provisionedPlans?: { capabilityStatus: string; provisioningStatus: string; service: string }[];
  verifiedDomains: { name: string; type: string; isDefault: boolean; isInitial: boolean; capabilities: string }[];
}

/** A domain of the tenant (/domains), verified or not. */
export interface Domain {
  id: string;
  isVerified: boolean;
  isDefault: boolean;
  isInitial: boolean;
  isRoot: boolean;
  authenticationType: string;
  supportedServices: string[];
}

export interface Actor {
  source: string; // admin, graph (a tool through the Graph API), or login
  agent?: string;
  call?: number;
}

export interface HistoryEvent {
  seq: number;
  time: string;
  type: string;
  actor: Actor;
  text: string;
}

export interface Endpoint {
  method: string;
  path: string;
  area: string;
  summary: string;
  writes: boolean;
  query?: string[]; // the query options that Dolly answers
  doc?: string; // the page of Microsoft Learn about the call
  schema?: string; // the schema of the objects, for the properties of $filter
  /** The model of what the call answers: a list of it (many), or one. It links to the model explorer. */
  returns?: { model: string; many?: boolean; delta?: boolean };
  /** The model that the body of the call takes, and for which job (post or patch): the link to the model explorer. */
  takes?: { model: string; use: "post" | "patch" };
  graphQuery?: string[]; // the query options that the description of Graph lists for the call
  graphHeaders?: string[];
  /** The key of the page of the reference that the call is on. The server sets it from the markdown files. */
  resource?: string;
  /** The section that the call is in, when its page only covers it (/me on the page of the users). */
  section?: string;
  /** The text of the call, from the markdown files. */
  notes?: CallNotes;
  calls: number;
  errors: number;
  lastStatus?: number;
}

/** The text that a markdown file has for a call: the part before the first title, and the parts with a title. */
export interface CallNotes {
  key: string;
  body: string; // markdown
  sections?: { title: string; body: string }[];
  example?: CallExample;
}

/** A request of a call and its answer, from the part "### Example". {base} is filled by the page. */
export interface CallExample {
  method: string;
  path: string; // {base}/v1.0/groups/{group-id}/members/$ref
  headers?: { name: string; value: string }[];
  body?: string;
  status: number;
  response?: string;
}

/** A page of the reference, from a markdown file. */
export interface PageDoc {
  resource: string;
  name: string;
  order: number;
  description: string; // markdown
  /** "start" for the first page of the reference, "usage" for a page about how to use the API (query options, batch, metadata); none for a resource. */
  group?: string;
}

/** One form of $filter that Dolly answers. The text comes from the table that answers it. */
export interface FilterForm {
  name: string;
  syntax: string;
  example: string;
  note: string;
  needsConsistency: boolean;
  /** The resource that the example is for: user, servicePrincipal. */
  resource: string;
}

export interface SearchForm {
  syntax: string;
  example: string;
  note: string;
  fields: string[];
  needsConsistency: boolean;
}

/** A property that Graph says $filter works on, with the words of Graph about it. */
export interface FilterProperty {
  name: string;
  type: string;
  filter: string;
}

/** When an operator works on a property of a directory object. Microsoft's table says it. */
export type Mode = "default" | "default+advanced" | "defaultOnly" | "advanced" | "none";

/** A property of a directory object, with what $filter and $orderby need on it. */
export interface FilterRule {
  property: string;
  operators: Record<string, Mode>; // eq, startsWith, ge/le, eqNull, count0, count1
  orderby?: Mode;
}

export interface QueryOption {
  name: string;
  text: string;
  /** What more the option needs on a directory object (a user, a group, a service principal, an application). */
  directory?: string;
  /** The forms of the option, written like the help of a command. */
  usage?: { syntax: string; note: string; example: string }[];
}

/** The answer of GET /api: the operations, and what to say about them. */
export interface ApiDocs {
  endpoints: Endpoint[];
  pages: PageDoc[];
  unsupported: UnsupportedCall[] | null;
  options: QueryOption[];
  filterForms: FilterForm[];
  searchForm: SearchForm;
  filterProperties: Record<string, FilterProperty[]>;
  /** For a directory object (user, group, servicePrincipal): the rules of Graph for each property. */
  filterRules: Record<string, FilterRule[]>;
  /** The kinds of object, with their properties and links: the model explorer. */
  models: Model[];
  /** The types that the properties of the models are made of, and what those are made of. */
  types: TypeModel[];
  /** The version of dollycli that the file of the static reference describes (only in that file). */
  version?: string;
}

/** One property of a model, and what a call can do with it. */
export interface ModelProperty {
  name: string;
  type: string;
  readOnly?: boolean;
  nullable?: boolean;
  /** A call with no $select gives it. */
  default?: boolean;
  /** The operators that Graph takes in $filter. */
  filter?: string;
  /** "required": the create call needs it. "accepted": it takes it. */
  create?: "required" | "accepted";
  /** The call that changes an object takes it. */
  update?: boolean;
  /** A call takes it and dollycli does not keep it (a password). */
  notKept?: boolean;
  /** The complex type or the list of values that it is made of: the page can open it (see ApiDocs.types). */
  ref?: string;
  /** What dollycli does with it that the type does not say. */
  note?: string;
}

/** A property of a complex type. */
export interface TypeProperty {
  name: string;
  type: string;
  ref?: string;
  nullable?: boolean;
}

/** A type that a property is made of: a complex type (passwordProfile) with properties of its own, or an enum with its values. */
export interface TypeModel {
  name: string;
  kind: "complex" | "enum";
  values?: string[];
  properties?: TypeProperty[];
}

/** A link from a model to another model, with the calls of dollycli on it. */
export interface ModelRelation {
  name: string;
  type: string;
  many?: boolean;
  calls?: string[];
}

/** A kind of object (a user, a group), with its properties and links. */
export interface Model {
  name: string;
  base?: string;
  /** The first part of the paths of its calls, and the page of the reference. */
  resource?: string;
  required?: string[];
  properties: ModelProperty[];
  relations: ModelRelation[];
  /** What Graph lists and dollycli does not serve. */
  other?: string[];
}

export interface UnsupportedCall {
  method: string;
  path: string;
  calls: number;
  status: number;
}

export interface CredState {
  state: "any" | "armed" | "captured";
  kind?: string;
  hint?: string;
  at?: string;
}

export interface ServicePrincipal {
  id: string;
  appId: string;
  displayName: string;
  auto: boolean;
  builtin?: string;
  mode: "open" | "enforce";
  credential: CredState;
  system: boolean;
  exemptFromThrottle: boolean;
  hideCalls: boolean;
  /** The tag WindowsAzureActiveDirectoryIntegratedApp: only a service principal with it is an enterprise application in Entra. */
  enterprise: boolean;
  /** The object ID of the app registration with the same client ID in this tenant. Missing: the app is registered in another tenant. */
  application?: string;
}

/** A subscription to change notifications (/subscriptions). */
export interface Subscription {
  id: string;
  resource: string;
  changeType: string;
  notificationUrl: string;
  clientState: string | null;
  expirationDateTime: string;
  applicationId: string | null;
}

/** A resource that a client can subscribe to: a path such as users or groups/{id}, and how long a subscription can last. */
export interface SubscribableResource {
  pattern: string;
  kind: string;
  maxMinutes: number;
}

/** One change notification that dollycli sent, and what came back. Status 0: no answer. */
export interface Delivery {
  time: string;
  subscriptionId: string;
  resource: string;
  changeType: string;
  url: string;
  status: number;
  millis: number;
  error?: string;
  /** What was sent (JSON). */
  body: string;
}

/** An app registration of this tenant (/applications). */
export interface AppRegistration {
  id: string;
  appId: string;
  displayName: string;
  signInAudience: string;
  /** How many permissions it asks for (requiredResourceAccess). */
  requested: number;
  /** How many app roles it defines (appRoles). */
  roles: number;
  /** The object ID of the service principal with the same client ID. Missing: no client has signed in with it yet. */
  servicePrincipal?: string;
}

/** An app role, as Graph writes it. An app registration defines it, and the service principal of the app has it. */
export interface AppRoleDef {
  id: string;
  displayName: string;
  description: string;
  /** The text in the claim roles of a token. null: the role has no value, so it is never in the claim. */
  value: string | null;
  /** User: users and groups can have the role. Application: another app can (an application permission). */
  allowedMemberTypes: ("User" | "Application")[];
  /** A role is disabled first, and then it can be removed. */
  isEnabled: boolean;
  /** Application: the app registration defines it. ServicePrincipal: only this tenant has it. */
  origin: string;
}

/** Who has a role of a service principal: a user, a group, or another service principal. */
export interface RoleAssignment {
  id: string;
  principalId: string;
  principalType: "User" | "Group" | "ServicePrincipal";
  principalDisplayName: string;
  appRoleId: string;
  /** For a group: how many users are its direct members. */
  userCount?: number;
}

export interface RoleAssignments {
  roles: AppRoleDef[];
  assignments: RoleAssignment[];
  /** How many different users the assignments reach: assigned alone, or through a group. */
  totalUsers?: number;
}

/** A scope that an app registration exposes: a delegated permission that a client can ask for. The value is in the claim scp of the token. */
export interface ApiScopeDef {
  id: string;
  value: string;
  /** User: a user can consent for himself or herself. Admin: only an administrator can consent. */
  type: "User" | "Admin";
  /** A scope is disabled first, and then it can be removed. */
  isEnabled: boolean;
  adminConsentDisplayName: string;
  adminConsentDescription: string;
  userConsentDisplayName: string | null;
  userConsentDescription: string | null;
}

/** A client that needs no consent for some of the scopes of an API. */
export interface PreAuthorizedClient {
  appId: string;
  delegatedPermissionIds: string[];
}

/** The API that an app registration exposes. */
export interface ApiSettings {
  identifierUris: string[];
  scopes: ApiScopeDef[];
  preAuthorizedApplications: PreAuthorizedClient[];
  requestedAccessTokenVersion: number | null;
}

export interface Usage {
  appId: string;
  calls: number;
  ru: number;
  throttled: number;
  /** The use by row of the cost table (for example "GET /users"). */
  routes?: Record<string, { calls: number; ru: number }>;
}

export interface Behavior {
  latencyMs: number;
  failPercent: number;
  failStatus: number;
  retryAfter: number;
  unauthorized: boolean;
  pageSize: number;
  throttle: boolean;
  /** The share of change notifications that are sent 2 to 4 times, with the same message. */
  duplicatePercent: number;
}

export type Kind = "delegated" | "application";

export interface Resource {
  id: string;
  appId: string;
  displayName: string;
  namespace: string;
  builtin?: string;
  application: number;
  delegated: number;
  /** Where the permissions are from, when the person added a file of their own tenant. */
  source?: string;
}

export interface Permission {
  id: string;
  value: string;
  displayName: string;
  description: string;
  admin: boolean;
  scope: string; // what the client asks for: https://graph.microsoft.com/User.Read, or .../.default
}

export interface AppGrant extends Permission {
  assignmentId: string;
  resourceId: string;
  resourceAppId: string;
  resourceName: string;
}

export interface DelegatedGrant {
  grantId: string;
  resourceId: string;
  resourceAppId: string;
  resourceName: string;
  consentType: "AllPrincipals" | "Principal";
  principalId?: string;
  principalName?: string;
  permissions: Permission[];
  scope: string; // the scope parameter that asks for all of them
}

export interface Grants {
  application: AppGrant[];
  delegated: DelegatedGrant[];
}

/** A drive (a document library) of a site, as the admin API gives it. */
export interface SiteDrive {
  id: string;
  name: string;
  description: string;
  webUrl: string;
}

/** A SharePoint site, as the admin API gives it: what Graph shows, and the kind, the group, and the drives (Graph does not show those). */
export interface Site {
  id: string;
  name: string;
  displayName: string;
  description: string;
  webUrl: string;
  /** "group": the team site of a Microsoft 365 group. "sharepoint": a site with no group. */
  kind: "group" | "sharepoint";
  groupId: string;
  groupName?: string;
  /** The ID of the site that has this one as a subsite. Empty for the root of a site collection. */
  parentId: string;
  path: string;
  drives: SiteDrive[];
}

/** A folder or a file on a drive, as the admin API lists it (flat: the portal makes the tree). */
export interface DriveItem {
  id: string;
  /** The ID of the folder that holds it. Empty for the root of the drive. */
  parentId: string;
  name: string;
  folder: boolean;
  size: number;
  mimeType?: string;
  modified: string;
}

export interface SitesAnswer {
  sites: Site[] | null;
  /** The Microsoft 365 groups that have no site yet. */
  groups: { id: string; displayName: string }[] | null;
}

/** The branding of the sign-in pages (/organization/{id}/branding): the default one, or a localization. */
export interface Branding {
  id: string;
  backgroundColor: string | null;
  headerBackgroundColor: string | null;
  signInPageText: string | null;
  usernameHintText: string | null;
  customAccountResetCredentialsUrl: string | null;
  customCannotAccessYourAccountText: string | null;
  customForgotMyPasswordText: string | null;
  customPrivacyAndCookiesText: string | null;
  customPrivacyAndCookiesUrl: string | null;
  customTermsOfUseText: string | null;
  customTermsOfUseUrl: string | null;
  cdnList: string[];
  backgroundImageRelativeUrl: string | null;
  bannerLogoRelativeUrl: string | null;
  headerLogoRelativeUrl: string | null;
  squareLogoRelativeUrl: string | null;
  squareLogoDarkRelativeUrl: string | null;
  faviconRelativeUrl: string | null;
  customCSSRelativeUrl: string | null;
  loginPageTextVisibilitySettings: Record<string, boolean | null>;
  loginPageLayoutConfiguration: { layoutTemplateType: string | null; isHeaderShown: boolean | null; isFooterShown: boolean | null };
}
