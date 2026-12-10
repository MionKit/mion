import type * as TF from '@mionjs/run-types/formats';
import type {TypedValidationCase} from './types.ts';

export interface UserProfile {
  email: TF.Email;
  age: TF.Number<{integer: true; min: 0; max: 120}>;
  username: TF.String<{minLength: 3; maxLength: 24}>;
  active: boolean;
}

export interface Address {
  city: TF.String<{minLength: 2; maxLength: 60}>;
  zip: TF.String<{minLength: 5; maxLength: 10}>;
}

export interface Customer {
  id: TF.UUID;
  email: TF.Email;
}

export interface OrderItem {
  sku: TF.String<{minLength: 4; maxLength: 16}>;
  qty: TF.Number<{integer: true; min: 1; max: 1000}>;
  price: TF.Number<{min: 0}>;
}

export interface Order {
  customer: Customer;
  shipping: Address;
  items: OrderItem[];
  note: string | null;
}

export interface ApiRequest {
  requestId: TF.UUIDv4;
  host: TF.Hostname;
  ip: TF.IPv4;
  retries: TF.Number<{integer: true; min: 0; max: 10}>;
  timeoutMs: TF.Number<{min: 10; max: 60000}>;
}

export interface Payment {
  card: TF.CreditCard;
  amount: TF.Number<{min: 0.01; max: 100000}>;
  currency: 'USD' | 'EUR' | 'GBP';
  reference: TF.String<{minLength: 4; maxLength: 32}>;
}

export interface BatchPayload {
  batchId: TF.UUID;
  tags: TF.FormattedArray<TF.String<{minLength: 2; maxLength: 20}>[], {minItems: 1; maxItems: 10}>;
  scores: TF.Number<{min: 0; max: 100}>[];
}

export interface Telemetry {
  cpuPct: TF.Number<{min: 0; max: 100}>;
  memMb: TF.Number<{integer: true; min: 1; max: 1048576}>;
  latencyMs: TF.Number<{min: 0}>;
  sampleRate: TF.Number<{min: 0; max: 1}>;
}

export const TYPED_VALIDATION = {
  user_profile: {
    title: 'User profile (email, age bounds, username length)',
    getSamples(): {valid: readonly UserProfile[]; invalid: readonly UserProfile[]} {
      return {
        valid: [
          {
            email: 'ada@example.com' as TF.Email,
            age: 36 as UserProfile['age'],
            username: 'ada_lovelace' as UserProfile['username'],
            active: true,
          },
          {
            email: 'grace.hopper@mion.io' as TF.Email,
            age: 85 as UserProfile['age'],
            username: 'ghopper' as UserProfile['username'],
            active: false,
          },
        ],
        invalid: [
          {
            email: 'not-an-email' as TF.Email,
            age: 36 as UserProfile['age'],
            username: 'ada_lovelace' as UserProfile['username'],
            active: true,
          },
          {
            email: 'ada@example.com' as TF.Email,
            age: 150 as UserProfile['age'],
            username: 'ad' as UserProfile['username'],
            active: true,
          },
        ],
      };
    },
  } satisfies TypedValidationCase<UserProfile>,

  nested_order: {
    title: 'Nested order (customer, address, item array)',
    getSamples(): {valid: readonly Order[]; invalid: readonly Order[]} {
      return {
        valid: [
          {
            customer: {
              id: '550e8400-e29b-41d4-a716-446655440000' as TF.UUID,
              email: 'buyer@example.com' as TF.Email,
            },
            shipping: {
              city: 'London' as Address['city'],
              zip: 'SW1A1' as Address['zip'],
            },
            items: [
              {sku: 'BOOK-001' as OrderItem['sku'], qty: 2 as OrderItem['qty'], price: 29.99 as OrderItem['price']},
              {sku: 'PEN-0042' as OrderItem['sku'], qty: 5 as OrderItem['qty'], price: 3.5 as OrderItem['price']},
            ],
            note: 'Leave at door',
          },
        ],
        invalid: [
          {
            customer: {
              id: 'not-a-uuid' as TF.UUID,
              email: 'buyer@example.com' as TF.Email,
            },
            shipping: {
              city: 'London' as Address['city'],
              zip: 'SW1A1' as Address['zip'],
            },
            items: [{sku: 'BOOK-001' as OrderItem['sku'], qty: 2 as OrderItem['qty'], price: 29.99 as OrderItem['price']}],
            note: null,
          },
          {
            customer: {
              id: '550e8400-e29b-41d4-a716-446655440000' as TF.UUID,
              email: 'buyer@example.com' as TF.Email,
            },
            shipping: {
              city: 'L' as Address['city'],
              zip: '123' as Address['zip'],
            },
            items: [{sku: 'AB' as OrderItem['sku'], qty: 0 as OrderItem['qty'], price: -1 as OrderItem['price']}],
            note: null,
          },
        ],
      };
    },
  } satisfies TypedValidationCase<Order>,

  api_request: {
    title: 'API request (UUIDv4, hostname, IPv4, retries, timeout)',
    getSamples(): {valid: readonly ApiRequest[]; invalid: readonly ApiRequest[]} {
      return {
        valid: [
          {
            requestId: '550e8400-e29b-41d4-a716-446655440000' as TF.UUIDv4,
            host: 'api.example.com' as TF.Hostname,
            ip: '192.168.1.42' as TF.IPv4,
            retries: 3 as ApiRequest['retries'],
            timeoutMs: 5000 as ApiRequest['timeoutMs'],
          },
        ],
        invalid: [
          {
            requestId: '550e8400-e29b-11d4-a716-446655440000' as TF.UUIDv4,
            host: 'api.example.com' as TF.Hostname,
            ip: '192.168.1.42' as TF.IPv4,
            retries: 3 as ApiRequest['retries'],
            timeoutMs: 5000 as ApiRequest['timeoutMs'],
          },
          {
            requestId: '550e8400-e29b-41d4-a716-446655440000' as TF.UUIDv4,
            host: '-bad-.host' as TF.Hostname,
            ip: '999.1.1.1' as TF.IPv4,
            retries: 99 as ApiRequest['retries'],
            timeoutMs: 1 as ApiRequest['timeoutMs'],
          },
        ],
      };
    },
  } satisfies TypedValidationCase<ApiRequest>,

  payment: {
    title: 'Payment (credit card Luhn, amount bounds, reference)',
    getSamples(): {valid: readonly Payment[]; invalid: readonly Payment[]} {
      return {
        valid: [
          {
            card: '4532015112830366' as TF.CreditCard,
            amount: 149.95 as Payment['amount'],
            currency: 'USD',
            reference: 'INV-2026-001' as Payment['reference'],
          },
        ],
        invalid: [
          {
            card: '4532015112830367' as TF.CreditCard,
            amount: 149.95 as Payment['amount'],
            currency: 'USD',
            reference: 'INV-2026-001' as Payment['reference'],
          },
          {
            card: '4532015112830366' as TF.CreditCard,
            amount: 0 as Payment['amount'],
            currency: 'EUR',
            reference: 'A' as Payment['reference'],
          },
        ],
      };
    },
  } satisfies TypedValidationCase<Payment>,

  batch_payload: {
    title: 'Batch payload (UUID, bounded string array, score bounds)',
    getSamples(): {valid: readonly BatchPayload[]; invalid: readonly BatchPayload[]} {
      return {
        valid: [
          {
            batchId: '550e8400-e29b-41d4-a716-446655440000' as TF.UUID,
            tags: ['alpha' as TF.String<{minLength: 2; maxLength: 20}>, 'beta' as TF.String<{minLength: 2; maxLength: 20}>] as BatchPayload['tags'],
            scores: [0 as BatchPayload['scores'][number], 75.5 as BatchPayload['scores'][number], 100 as BatchPayload['scores'][number]],
          },
        ],
        invalid: [
          {
            batchId: '550e8400-e29b-41d4-a716-446655440000' as TF.UUID,
            tags: [] as unknown as BatchPayload['tags'],
            scores: [101 as BatchPayload['scores'][number]],
          },
          {
            batchId: 'invalid-uuid' as TF.UUID,
            tags: ['x' as TF.String<{minLength: 2; maxLength: 20}>] as BatchPayload['tags'],
            scores: [-5 as BatchPayload['scores'][number]],
          },
        ],
      };
    },
  } satisfies TypedValidationCase<BatchPayload>,

  telemetry: {
    title: 'Telemetry (integer and range bounds, no regex)',
    getSamples(): {valid: readonly Telemetry[]; invalid: readonly Telemetry[]} {
      return {
        valid: [
          {
            cpuPct: 42.5 as Telemetry['cpuPct'],
            memMb: 4096 as Telemetry['memMb'],
            latencyMs: 12.3 as Telemetry['latencyMs'],
            sampleRate: 0.25 as Telemetry['sampleRate'],
          },
          {
            cpuPct: 0 as Telemetry['cpuPct'],
            memMb: 1024 as Telemetry['memMb'],
            latencyMs: 0 as Telemetry['latencyMs'],
            sampleRate: 1 as Telemetry['sampleRate'],
          },
        ],
        invalid: [
          {
            cpuPct: 105 as Telemetry['cpuPct'],
            memMb: 4096 as Telemetry['memMb'],
            latencyMs: 12.3 as Telemetry['latencyMs'],
            sampleRate: 0.25 as Telemetry['sampleRate'],
          },
          {
            cpuPct: 42.5 as Telemetry['cpuPct'],
            memMb: 12.5 as Telemetry['memMb'],
            latencyMs: -1 as Telemetry['latencyMs'],
            sampleRate: 1.5 as Telemetry['sampleRate'],
          },
        ],
      };
    },
  } satisfies TypedValidationCase<Telemetry>,
};
