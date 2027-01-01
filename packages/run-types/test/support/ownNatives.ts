// An author's types under the names of built-in classes.
export interface Map<K, V> {
  key: K;
  val: V;
}
export interface Set<T> {
  one: T;
}
export interface Date {
  day: string;
}
export interface RegExp {
  rule: string;
}
export interface Promise<T> {
  val: T;
}
export interface PromiseLike {
  key: string;
}
export interface ArrayBuffer {
  size: number;
}
export interface Frame extends ArrayBuffer {
  label: string;
}
export namespace Temporal {
  export interface PlainDate {
    day: string;
  }
}
