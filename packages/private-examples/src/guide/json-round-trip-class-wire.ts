import {createJsonEncoderFn, createJsonDecoderFn} from '@mionjs/run-types';
import {registerClassSerializer} from '@mionjs/run-types/runtime';

export class Temperature {
  constructor(public celsius: number) {}
}

registerClassSerializer<Temperature, string>(Temperature, {
  serialize: (temperature) => `${temperature.celsius}C`,
  deserialize: (text) => new Temperature(parseFloat(text)),
});

const encodeTemperature = createJsonEncoderFn<Temperature>();
const decodeTemperature = createJsonDecoderFn<Temperature>();

const json = encodeTemperature(new Temperature(21)) as string; // '"21C"'
const back = decodeTemperature(json) as Temperature;
back instanceof Temperature; // true
