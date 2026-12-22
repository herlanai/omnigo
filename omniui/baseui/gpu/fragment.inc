// Postfix instructions validated by paintcmd.Fragment.Valid. Keep the
// instruction numbers and scalar limits in sync with paintcmd/fragment.go.
float2 programInfo=fills[index+1u].color.xy;
uint beginCode=TO_UINT(programInfo.x),endCode=beginCode+TO_UINT(programInfo.y);
float2 shaderUV=clamp(localPos/box.zw,V2(0.0f,0.0f),V2(1.0f,1.0f));
float2 dimensions=box.zw/thickness;
float stackValues[12];
uint sp=0u;
for(uint pc=beginCode;pc<endCode;pc++){
    float2 instruction=fills[pc].bounds.xy;
    uint opcode=TO_UINT(instruction.x);
    float val=instruction.y;
    if(opcode<=7u){
        if(opcode==1u) val=shaderUV.x*dimensions.x;
        if(opcode==2u) val=shaderUV.y*dimensions.y;
        if(opcode==3u) val=shaderUV.x;
        if(opcode==4u) val=shaderUV.y;
        if(opcode==5u) val=dimensions.x;
        if(opcode==6u) val=dimensions.y;
        if(opcode==7u) val=dist/thickness;
    }else if(opcode<=13u){
        sp-=2u;
        float leftValue=stackValues[sp],rightValue=stackValues[sp+1u];
        if(opcode==8u) val=leftValue+rightValue;
        if(opcode==9u) val=leftValue-rightValue;
        if(opcode==10u) val=leftValue*rightValue;
        if(opcode==11u) val=rightValue==0.0f?0.0f:leftValue/rightValue;
        if(opcode==12u) val=min(leftValue,rightValue);
        if(opcode==13u) val=max(leftValue,rightValue);
    }else if(opcode<=19u){
        sp--;
        float operand=stackValues[sp];
        if(opcode==14u) val=sin(operand);
        if(opcode==15u) val=cos(operand);
        if(opcode==16u) val=ABS2(operand);
        if(opcode==17u) val=sqrt(max(0.0f,operand));
        if(opcode==18u) val=floor(operand);
        if(opcode==19u) val=operand-floor(operand);
    }else{
        sp-=3u;
        float a0=stackValues[sp],a1=stackValues[sp+1u],a2=stackValues[sp+2u];
        if(opcode==20u) val=a0+(a1-a0)*a2;
        if(opcode==21u){
            float portion=a1==a0?0.0f:UNIT((a2-a0)/(a1-a0));
            val=portion*portion*(3.0f-2.0f*portion);
        }
        if(opcode==22u) val=min(a2,max(a1,a0));
    }
    stackValues[sp]=clamp(val,-1000000.0f,1000000.0f);
    sp++;
}
ink=floor(UNIT(V4(stackValues[0],stackValues[1],stackValues[2],stackValues[3]))*255.0f+0.5f);
