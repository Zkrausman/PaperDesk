import {useState,useEffect,type ReactNode} from "react";
import {Box,FormControl,InputLabel,NativeSelect,Stack,TextField,Typography} from "@mui/material";
import {dateValid,intervalValid} from "./model.ts";

export type Option={value:string;label:string};
export function options(values:string[]):Option[]{return values.map(value=>({value,label:value}));}
export function SelectField({label,value,onChange,items,disabled=false}:{label:string;value:string;onChange:(value:string)=>void;items:Option[];disabled?:boolean}){
  return <FormControl fullWidth variant="standard" disabled={disabled}>
    <InputLabel shrink>{label}</InputLabel>
    <NativeSelect value={value} onChange={event=>onChange(event.target.value)} inputProps={{"aria-label":label}}>
      {items.map(item=><option key={item.value} value={item.value}>{item.label}</option>)}
    </NativeSelect>
  </FormControl>;
}
export function Section({eyebrow,title,children}:{eyebrow?:string;title:string;children:ReactNode}){
  return <Stack spacing={1.6}><Box>{eyebrow&&<Typography variant="overline" color="text.secondary">{eyebrow}</Typography>}<Typography component="h2" variant="h2">{title}</Typography></Box>{children}</Stack>;
}
export function IntervalField({label,value,onChange,disabled=false}:{label:string;value:number;onChange:(n:number)=>void;disabled?:boolean}){
  const [text,setText]=useState(String(value));
  useEffect(()=>setText(String(value)),[value]);
  const invalid=text===""||!intervalValid(Number(text));
  function commit(){if(!invalid)onChange(Number(text));else setText(String(value));}
  return <TextField fullWidth size="small" type="number" label={label} value={text} disabled={disabled} error={invalid}
      helperText={invalid?"Enter a whole number from 5 to 1440":"5–1440 minutes · preview only"}
      slotProps={{htmlInput:{min:5,max:1440,step:1}}} onChange={e=>setText(e.target.value)} onBlur={commit} onKeyDown={e=>{if(e.key==="Enter"){e.preventDefault();(e.currentTarget as HTMLElement).querySelector("input")?.blur();}}}/>;
}
export function DateField({label,value,onChange,disabled=false}:{label:string;value:string;onChange:(s:string)=>void;disabled?:boolean}){
  return <TextField fullWidth label={label} type="date" value={value} disabled={disabled} slotProps={{inputLabel:{shrink:true},htmlInput:{min:"1970-01-01",max:"2100-12-31"}}} onChange={e=>{if(dateValid(e.target.value))onChange(e.target.value);}} helperText="Leave blank for current date"/>;
}
