export type ApiStatus = {
  application: string;
  status: string;
};

export type GroupType = {
  id: number;
  uuid: string;
  type_code: string;
  type_name: string;
  description?: string;
  status: string;
};

export type Location = {
  id: number;
  uuid: string;
  code: string;
  country: string;
  sub_region?: string;
  district?: string;
  county?: string;
  subcounty?: string;
  division?: string;
  parish?: string;
  village?: string;
};

export type GroupMemberInput = {
  member_number: string;
  member_role?: string;
  membership_number?: string;
  join_date: string;
  exit_date?: string | null;
  is_current: boolean;
};

export type GroupRegistrationPayload = {
  total_members?: number | null;
  male_members?: number | null;
  female_members?: number | null;

  group_name: string;
  group_type: string;
  registration_date?: string | null;
  registration_number?: string | null;
  phone_number?: string | null;
  email?: string | null;
  status: string;
  created_by: string;
  is_current: boolean;
  address: {
    country?: string | null;
    sub_region?: string | null;
    district?: string | null;
    county?: string | null;
    subcounty?: string | null;
    parish?: string | null;
    village?: string | null;
    plot_number?: string | null;
    postal_address?: string | null;
    latitude?: number | null;
    longitude?: number | null;
    is_primary: boolean;
    status: string;
    effective_start_date: string;
    effective_end_date?: string | null;
  };
  members: GroupMemberInput[];
};

export type CreatedGroup = GroupRegistrationPayload & {
  group_number: string;
  facility_group_number: string;
  id: number;
  organisation_unit_id?: number;
  facility_name?: string;
  uuid: string;
  group_type_id: number;
  created_at: string;
  updated_at: string;
};
